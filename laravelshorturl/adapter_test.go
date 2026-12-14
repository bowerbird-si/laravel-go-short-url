package laravelshorturl_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url"
	"github.com/bowerbird-si/laravel-go-short-url/laravelshorturl"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const destination = "https://example.com/article"
const testIP = "192.0.2.10"

func sqliteDB(t *testing.T, path string) *db.DB {
	t.Helper()
	conn, err := db.Open(db.Config{URL: "sqlite:" + path}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func appOptions(t *testing.T) laravel.Options {
	t.Helper()
	return laravel.Options{
		Env:     config.NewEnv(map[string]string{"APP_ENV": "testing"}),
		DB:      sqliteDB(t, filepath.Join(t.TempDir(), "links.db")),
		Drivers: []db.Driver{sqlite.Driver},
	}
}

func testApp(t *testing.T, configure ...func(*laravelshorturl.Config)) *laraveltest.Client {
	t.Helper()
	options := appOptions(t)
	options.Packages = []laravel.Package{laravelshorturl.New(configure...)}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()
	return client
}

func makeLink(t *testing.T, ctx context.Context, key, target string, configure func(*shorturl.Builder)) *shorturl.ShortURL {
	t.Helper()
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		t.Fatal(err)
	}
	builder.URLKey(key).DestinationURL(target)
	if configure != nil {
		configure(builder)
	}
	link, err := builder.Make(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func TestMigrations(t *testing.T) {
	conn := sqliteDB(t, ":memory:")
	ctx := conn.Context(t.Context())
	migrator := db.Migrator{DB: conn, Migrations: laravelshorturl.Migrations("standalone")}
	for _, want := range []int{2, 0} {
		if ran, err := migrator.Migrate(ctx); ran != want || err != nil {
			t.Fatalf("migrate = %d, %v; want %d", ran, err, want)
		}
	}
	for table, want := range map[string][]string{
		"short_urls": {
			"id", "destination_url", "url_key", "default_short_url", "single_use", "forward_query_params", "track_visits",
			"redirect_status_code", "track_ip_address", "track_operating_system", "track_operating_system_version",
			"track_browser", "track_browser_version", "track_referer_url", "track_device_type", "activated_at",
			"deactivated_at", "created_at", "updated_at",
		},
		"short_url_visits": {
			"id", "short_url_id", "ip_address", "operating_system", "operating_system_version", "browser",
			"browser_version", "referer_url", "device_type", "visited_at", "created_at", "updated_at",
		},
	} {
		columns, err := conn.Schema().Columns(ctx, table)
		var names []string
		for _, column := range columns {
			names = append(names, column.Name)
		}
		if err != nil || !reflect.DeepEqual(names, want) {
			t.Fatalf("%s columns = %v, %v; want %v", table, names, err, want)
		}
	}
	if ok, err := conn.Schema().HasIndex(ctx, "short_url_visits", "short_url_id"); !ok || err != nil {
		t.Fatalf("visit foreign key index = %v, %v", ok, err)
	}

	store := &laravelshorturl.DBStore{Connection: "standalone"}
	record := &shorturl.ShortURL{URLKey: "Case", DestinationURL: destination, RedirectStatusCode: 301}
	if err := store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	duplicate := *record
	if err := store.Create(ctx, &duplicate); !errors.Is(err, shorturl.ErrKeyExists) {
		t.Fatalf("duplicate key = %v", err)
	}
	duplicate.URLKey = "case"
	if err := store.Create(ctx, &duplicate); err != nil {
		t.Fatalf("case-sensitive key insert: %v", err)
	}
	links, err := store.FindByDestinationURL(ctx, destination)
	if err != nil || len(links) != 2 || links[0].ID != record.ID || links[1].ID != duplicate.ID ||
		!links[0].ActivatedAt.IsZero() || links[0].DeactivatedAt != nil ||
		links[0].CreatedAt.Location() != time.UTC || !links[0].CreatedAt.Equal(record.CreatedAt.Truncate(time.Microsecond)) {
		t.Fatalf("destination lookup = %+v, %v", links, err)
	}

	now := time.Now().UTC()
	_, _, err = store.ClaimAndRecordVisit(ctx, record.URLKey, now, func(*shorturl.ShortURL) (*shorturl.ShortURLVisit, error) {
		return &shorturl.ShortURLVisit{VisitedAt: now}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("short_urls").Where("id", "=", record.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if count, err := store.VisitCount(ctx, record.ID); count != 0 || err != nil {
		t.Fatalf("visits after deleting parent = %d, %v", count, err)
	}
}

func TestRoutes(t *testing.T) {
	for _, test := range []struct {
		name, prefix, path string
		manual             bool
	}{
		{name: "default", prefix: "/short", path: "/short/link"},
		{name: "custom", prefix: "/s/", path: "/s/link"},
		{name: "empty", path: "/link"},
		{name: "manual", prefix: "/custom", path: "/custom/link", manual: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := appOptions(t)
			middleware := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				return next(r).WithHeader("X-Link-Middleware", "ran")
			})
			options.Packages = []laravel.Package{laravelshorturl.New(func(cfg *laravelshorturl.Config) {
				if test.name != "default" {
					cfg.Prefix = test.prefix
				}
				cfg.DisableDefaultRoute = test.manual
				cfg.Middleware = []web.Middleware{middleware}
			})}
			if test.manual {
				options.Routes.Bare = func(route *routing.Router, _ *config.Config) {
					laravelshorturl.Routes(route, test.prefix, middleware)
				}
			}
			client := laraveltest.New(t, options)
			client.Command("migrate").AssertSuccessful()
			link := makeLink(t, client.Context(), "link", destination, nil)
			parsed, err := url.Parse(link.DefaultShortURL)
			if err != nil || parsed.Path != test.path || parsed.Host == "" {
				t.Fatalf("generated URL = %q, %v", link.DefaultShortURL, err)
			}
			httpClient := client.WithoutRedirects()
			response := httpClient.Get(test.path).AssertStatus(http.StatusMovedPermanently).
				AssertHeader("Location", destination).AssertHeader("X-Link-Middleware", "ran")
			if response.Request == nil || !response.Request.RouteIs("short-url.invoke") {
				t.Fatal("redirect route is missing its short-url.invoke name")
			}
			if test.manual {
				httpClient.Get("/short/link").AssertStatus(http.StatusNotFound)
			}
		})
	}
}

func TestRedirectStatusQueryAndEncodedKeys(t *testing.T) {
	client := testApp(t)
	httpClient := client.WithoutRedirects()
	for _, test := range []struct {
		key, segment string
		status       int
		forward      bool
	}{
		{"301", "301", 301, false},
		{"two words", "two+words", 302, true},
		{"two+words", "two%2Bwords", 307, true},
		{"été", "%C3%A9t%C3%A9", 308, true},
	} {
		target := destination + "?x=1#section"
		makeLink(t, client.Context(), test.key, target, func(b *shorturl.Builder) {
			b.RedirectStatusCode(test.status).ForwardQueryParams(test.forward)
		})
		want := target
		if test.forward {
			want = destination + "?x=1&z=2&z=3&y=%2B#section"
		}
		httpClient.Get("/short/"+test.segment+"?z=2&z=3&y=%2B").AssertStatus(test.status).
			AssertHeader("Location", want).AssertHeaderMissing("Cache-Control")
	}
}

func TestSingleUse(t *testing.T) {
	client := testApp(t)
	httpClient := client.WithoutRedirects()
	makeLink(t, client.Context(), "single", destination, func(b *shorturl.Builder) { b.SingleUse(true) })
	httpClient.Get("/short/single").AssertStatus(http.StatusMovedPermanently).AssertHeader("Cache-Control", "no-store")
	httpClient.Get("/short/single").AssertStatus(http.StatusNotFound)

	record := makeLink(t, client.Context(), "concurrent", destination, func(b *shorturl.Builder) {
		b.SingleUse(true).TrackVisits(false)
	})
	const requests = 12
	start := make(chan struct{})
	status := make(chan int, requests)
	var wg sync.WaitGroup
	for range requests {
		wg.Go(func() {
			<-start
			status <- httpClient.Get("/short/concurrent").Status
		})
	}
	close(start)
	wg.Wait()
	close(status)
	redirects := 0
	for code := range status {
		switch code {
		case http.StatusMovedPermanently:
			redirects++
		case http.StatusNotFound:
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if redirects != 1 {
		t.Fatalf("redirects = %d; want 1", redirects)
	}
	if count, err := laravelshorturl.From(client.Context()).Store().VisitCount(client.Context(), record.ID); count != 1 || err != nil {
		t.Fatalf("visits = %d, %v", count, err)
	}
}

func TestActivationWindow(t *testing.T) {
	activation := time.Date(2026, 12, 14, 11, 0, 0, 0, time.FixedZone("CET", 3600))
	expiry := activation.Add(time.Hour)
	now := activation.Add(-time.Second)
	client := testApp(t, func(cfg *laravelshorturl.Config) { cfg.Clock = func() time.Time { return now } })
	record := makeLink(t, client.Context(), "window", destination, func(b *shorturl.Builder) {
		b.ActivateAt(activation).DeactivateAt(expiry)
	})
	httpClient := client.WithoutRedirects()
	httpClient.Get("/short/window").AssertStatus(http.StatusNotFound)
	for _, instant := range []time.Time{activation, expiry} {
		now = instant
		httpClient.Get("/short/window").AssertStatus(http.StatusMovedPermanently).AssertHeader("Cache-Control", "no-store")
	}
	now = expiry.Add(time.Second)
	httpClient.Get("/short/window").AssertStatus(http.StatusNotFound)
	stored, err := laravelshorturl.FindByKey(client.Context(), record.URLKey)
	if err != nil || !stored.ActivatedAt.Equal(activation) || stored.DeactivatedAt == nil || !stored.DeactivatedAt.Equal(expiry) {
		t.Fatalf("stored window = %+v, %v", stored, err)
	}
}

func TestMetadataAndVisitedEvent(t *testing.T) {
	client := testApp(t)
	fake := eventtest.New(client)
	httpClient := client.WithIP(testIP).From("https://example.org/referrer").
		WithHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0) Chrome/121.0.1.0").WithoutRedirects()
	ctx := client.Context()
	for _, test := range []struct {
		key       string
		track, ip bool
	}{
		{"tracking", true, true},
		{"without-ip", true, false},
		{"without-tracking", false, true},
	} {
		link := makeLink(t, ctx, test.key, destination, func(b *shorturl.Builder) {
			b.TrackVisits(test.track).TrackIPAddress(test.ip)
		})
		httpClient.Get("/short/" + test.key).AssertStatus(http.StatusMovedPermanently)
		visits, err := laravelshorturl.Visits(ctx, link.ID)
		if err != nil || len(visits) != 1 {
			t.Fatalf("%s visits = %+v, %v", test.key, visits, err)
		}
		visit := visits[0]
		nulls := db.Table("short_url_visits").Where("id", "=", visit.ID).WhereNull("ip_address")
		null, err := nulls.Exists(ctx)
		if err != nil || null != (!test.track || !test.ip) {
			t.Fatalf("%s: IP is SQL NULL = %v, %v", test.key, null, err)
		}
		if (null && visit.IPAddress != nil) || (!null && (visit.IPAddress == nil || *visit.IPAddress != testIP)) ||
			(visit.RefererURL != nil) != test.track || (visit.Browser != nil) != test.track {
			t.Fatalf("%s: unexpected visit metadata %+v", test.key, visit)
		}
		fake.AssertDispatched[laravelshorturl.ShortURLVisited](func(e laravelshorturl.ShortURLVisited) bool {
			return e.ShortURL.ID == link.ID && e.Visit.ID == visit.ID && reflect.DeepEqual(e.Visit.IPAddress, visit.IPAddress)
		})
	}
	fake.AssertDispatchedTimes[laravelshorturl.ShortURLVisited](3)
}

func TestEventWaitsForOuterCommit(t *testing.T) {
	client := testApp(t)
	fake := eventtest.New(client)
	ctx := client.Context()
	link := makeLink(t, ctx, "rollback", destination, nil)
	rollback := errors.New("roll back test visit")
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := laravelshorturl.From(ctx).Resolve(ctx, link.URLKey, shorturl.VisitInput{}); err != nil {
			return err
		}
		fake.AssertNothingDispatched()
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("transaction = %v", err)
	}
	fake.AssertNothingDispatched()
	if count, err := laravelshorturl.From(ctx).Store().VisitCount(ctx, link.ID); count != 0 || err != nil {
		t.Fatalf("visits after rollback = %d, %v", count, err)
	}
}

type sequenceGenerator struct {
	keys []string
}

func (g *sequenceGenerator) GenerateRandom() (string, error) {
	key := g.keys[0]
	g.keys = g.keys[1:]
	return key, nil
}

func (g *sequenceGenerator) GenerateKeyUsing(int64) (string, error) {
	return "", errors.New("unexpected seeded generation")
}

func TestCollisionAtInsertIsRetried(t *testing.T) {
	generator := &sequenceGenerator{keys: []string{"collision", "fresh"}}
	client := testApp(t, func(cfg *laravelshorturl.Config) { cfg.KeyGenerator = generator })
	ctx := client.Context()
	store := laravelshorturl.From(ctx).Store()
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fired := false
	record, err := builder.DestinationURL(destination).BeforeCreate(func(record *shorturl.ShortURL) {
		if fired {
			return
		}
		fired = true
		copy := *record
		if err := store.Create(ctx, &copy); err != nil {
			t.Fatal(err)
		}
	}).Make(ctx)
	if err != nil || record.URLKey != "fresh" || len(generator.keys) != 0 {
		t.Fatalf("make after collision = %+v, %v", record, err)
	}
}

func TestTamperedDestination(t *testing.T) {
	client := testApp(t)
	fake := eventtest.New(client)
	ctx := client.Context()
	id, err := db.Table("short_urls").InsertGetID(ctx, db.Values{
		"url_key": "tampered", "destination_url": "javascript:alert(1)", "default_short_url": "/short/tampered",
		"single_use": true, "track_visits": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Get("/short/tampered").AssertStatus(http.StatusInternalServerError).AssertHeaderMissing("Location")
	if count, err := laravelshorturl.From(ctx).Store().VisitCount(ctx, id); count != 0 || err != nil {
		t.Fatalf("visits after refused redirect = %d, %v", count, err)
	}
	fake.AssertNothingDispatched()
}
