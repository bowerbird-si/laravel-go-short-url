package laravelshorturl_test

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url/laravelshorturl"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func TestCookbookSingleUseInviteLink(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	current := now
	options := appOptions(t)
	options.Packages = []laravel.Package{
		laravelshorturl.New(func(cfg *laravelshorturl.Config) {
			cfg.KeyLength = 22
			cfg.Clock = func() time.Time { return current }
		}),
	}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()

	builder, err := laravelshorturl.NewBuilder(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	link, err := builder.
		DestinationURL("https://example.com/invites/onboarding").
		SingleUse(true).
		RedirectStatusCode(http.StatusFound).
		ActivateAt(now.Add(5 * time.Minute)).
		DeactivateAt(now.Add(24 * time.Hour)).
		Make(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(link.URLKey) != 22 {
		t.Fatalf("invite key length = %d, want 22", len(link.URLKey))
	}

	// Not active yet.
	client.WithoutRedirects().Get("/short/" + link.URLKey).AssertStatus(http.StatusNotFound)

	// Active window: first visit succeeds with 302 and Cache-Control: no-store.
	current = now.Add(10 * time.Minute)
	res := client.WithoutRedirects().Get("/short/" + link.URLKey)
	res.AssertStatus(http.StatusFound)
	res.AssertHeader("Location", "https://example.com/invites/onboarding")
	res.AssertHeader("Cache-Control", "no-store")

	// Second visit fails with 404.
	client.WithoutRedirects().Get("/short/" + link.URLKey).AssertStatus(http.StatusNotFound)
}

func TestCookbookQueryForwardingWithFragment(t *testing.T) {
	options := appOptions(t)
	options.Packages = []laravel.Package{laravelshorturl.New()}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()

	builder, err := laravelshorturl.NewBuilder(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	link, err := builder.
		DestinationURL("https://example.com/launch?ref=newsletter#pricing").
		URLKey("launch-2026").
		ForwardQueryParams(true).
		Make(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	res := client.WithoutRedirects().Get("/short/" + link.URLKey + "?utm_source=digest&utm_medium=email")
	res.AssertStatus(http.StatusMovedPermanently)
	res.AssertHeader("Location", "https://example.com/launch?ref=newsletter&utm_source=digest&utm_medium=email#pricing")
}

func TestCookbookPrivacyNoIPAndVisitedEvent(t *testing.T) {
	var observedLinkID int64
	var observedVisitID int64
	options := appOptions(t)
	options.Packages = []laravel.Package{
		laravelshorturl.New(func(cfg *laravelshorturl.Config) {
			cfg.Tracking.Fields.IPAddress = false
		}),
	}
	options.Listeners = []laravel.Listener{
		laravel.Listen(func(ctx context.Context, visited laravelshorturl.ShortURLVisited) error {
			slog.InfoContext(ctx, "short link visited", "short_url_id", visited.ShortURL.ID, "visit_id", visited.Visit.ID)
			observedLinkID = visited.ShortURL.ID
			observedVisitID = visited.Visit.ID
			return nil
		}),
	}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()

	builder, err := laravelshorturl.NewBuilder(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	link, err := builder.
		DestinationURL("https://example.com/privacy-first").
		TrackVisits(true).
		TrackIPAddress(false).
		Make(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.WithIP("192.0.2.42").
		WithoutRedirects().
		Get("/short/" + link.URLKey).
		AssertStatus(http.StatusMovedPermanently)

	visits, err := laravelshorturl.Visits(client.Context(), link.ID)
	if err != nil || len(visits) != 1 {
		t.Fatalf("visits = %d, %v", len(visits), err)
	}
	if visits[0].IPAddress != nil {
		t.Fatalf("expected nil IP address, got %q", *visits[0].IPAddress)
	}
	if observedLinkID != link.ID || observedVisitID != visits[0].ID {
		t.Fatalf("listener got short_url_id=%d visit_id=%d, want %d and %d", observedLinkID, observedVisitID, link.ID, visits[0].ID)
	}
}

func TestCookbookCustomRoutesAndSeededKey(t *testing.T) {
	customHeader := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		return next(r).WithHeader("X-Short-URL-Route", "custom")
	})
	options := appOptions(t)
	options.Packages = []laravel.Package{
		laravelshorturl.New(func(cfg *laravelshorturl.Config) {
			cfg.DisableDefaultRoute = true
			cfg.Prefix = "/go"
		}),
	}
	options.Routes = laravel.Routes{
		Bare: func(route *routing.Router, _ *config.Config) {
			laravelshorturl.Routes(route, "/go", customHeader)
		},
	}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()

	builder, err := laravelshorturl.NewBuilder(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	link, err := builder.
		DestinationURL("https://example.com/archive").
		GenerateKeyUsing(123).
		Make(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if link.URLKey != "4ZRw4" {
		t.Fatalf("seeded key = %q; want 4ZRw4", link.URLKey)
	}

	client.WithoutRedirects().Get("/short/4ZRw4").AssertStatus(http.StatusNotFound)
	res := client.WithoutRedirects().Get("/go/4ZRw4")
	res.AssertStatus(http.StatusMovedPermanently)
	res.AssertHeader("Location", "https://example.com/archive")
	res.AssertHeader("X-Short-URL-Route", "custom")
}
