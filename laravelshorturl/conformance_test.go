package laravelshorturl_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url"
	fixture "github.com/bowerbird-si/laravel-go-short-url/internal/conformancetest"
	"github.com/bowerbird-si/laravel-go-short-url/laravelshorturl"
	"go.laravel.com/db"
	"go.laravel.com/eventtest"
)

func TestAdapterConfigDefaultsMatchPHPFixtures(t *testing.T) {
	defaults := fixture.Load[fixture.Defaults](t, "..", "config-defaults.json")
	cfg := laravelshorturl.DefaultConfig()
	checked := 0
	if !reflect.DeepEqual(cfg.Config, shorturl.DefaultConfig()) || cfg.Clock == nil ||
		cfg.Store != nil || cfg.KeyGenerator != nil || cfg.UserAgentDriver != nil {
		t.Errorf("unexpected adapter defaults: %+v", cfg)
	}
	for _, tc := range defaults.Cases {
		switch tc.Key {
		case "connection":
			t.Run(tc.ID, func(t *testing.T) {
				fixture.AssertJSON(t, nil, tc.Expected)
				if cfg.Connection != "" {
					t.Errorf("Connection = %q, want default connection", cfg.Connection)
				}
			})
		case "middleware":
			t.Run(tc.ID, func(t *testing.T) {
				fixture.AssertJSON(t, []string{}, tc.Expected)
				if cfg.Middleware != nil {
					t.Errorf("Middleware = %v, want nil", cfg.Middleware)
				}
			})
		case "disable_default_route":
			t.Run(tc.ID, func(t *testing.T) {
				fixture.AssertJSON(t, cfg.DisableDefaultRoute, tc.Expected)
			})
		default:
			continue
		}
		checked++
	}
	if checked != 3 || len(defaults.Cases) != 20 {
		t.Errorf("adapter config defaults = %d of %d, want 3 of 20", checked, len(defaults.Cases))
	}
}

func TestAdapterRedirectsMatchPHPFixtures(t *testing.T) {
	fixtures := fixture.Load[fixture.Redirects](t, "..", "resolver-and-redirect.json")
	if len(fixtures.RedirectCases) != 17 {
		t.Fatalf("redirect cases = %d, want 17", len(fixtures.RedirectCases))
	}
	for _, tc := range fixtures.RedirectCases {
		t.Run(tc.ID, func(t *testing.T) {
			if tc.ID != tc.Input.ID || len(tc.Responses) != tc.RequestCount() {
				t.Fatal("inconsistent redirect fixture")
			}
			client := testApp(t, func(cfg *laravelshorturl.Config) {
				cfg.Clock = func() time.Time { return fixtures.FrozenNow }
			})
			ctx := client.Context()
			fake := eventtest.New(client)
			svc := laravelshorturl.From(ctx)
			var link *shorturl.ShortURL
			if tc.Input.ShortURL != nil {
				link = tc.Input.ShortURL.Record()
				if err := svc.Store().Create(ctx, link); err != nil {
					t.Fatal(err)
				}
			}
			request := tc.Input.Request
			httpClient := client.WithIP(request.IP).WithoutRedirects()
			if request.UserAgent != "" {
				httpClient = httpClient.WithHeader("User-Agent", request.UserAgent)
			}
			if request.Referer != "" {
				httpClient = httpClient.From(request.Referer)
			}
			for _, want := range tc.Responses {
				// Requests are issued in order so the second response exercises a committed visit.
				response := httpClient.Get(request.Path).AssertStatus(want.Status)
				if want.Location == nil {
					response.AssertHeaderMissing("Location")
				} else {
					response.AssertHeader("Location", *want.Location)
				}
			}

			total, err := db.Table("short_url_visits").Count(ctx)
			if err != nil || int64(total) != tc.VisitCount {
				t.Fatalf("SQL visit count = %d, %v, want %d", total, err, tc.VisitCount)
			}
			if tc.EventsDispatched == 0 {
				fake.AssertNothingDispatched()
			} else {
				fake.AssertDispatchedTimes[laravelshorturl.ShortURLVisited](tc.EventsDispatched)
			}
			if link == nil {
				return
			}
			count, err := svc.Store().VisitCount(ctx, link.ID)
			if err != nil || count != tc.VisitCount {
				t.Fatalf("link visit count = %d, %v, want %d", count, err, tc.VisitCount)
			}
			stored, err := laravelshorturl.FindByKey(ctx, link.URLKey)
			if err != nil || stored.ID != link.ID || stored.DestinationURL != link.DestinationURL {
				t.Fatalf("FindByKey(%q) = %+v, %v", link.URLKey, stored, err)
			}
			links, err := laravelshorturl.FindByDestinationURL(ctx, link.DestinationURL)
			if err != nil || len(links) != 1 || !reflect.DeepEqual(links[0], *stored) {
				t.Fatalf("FindByDestinationURL(%q) = %+v, %v", link.DestinationURL, links, err)
			}
			visits, err := laravelshorturl.Visits(ctx, link.ID)
			if err != nil || len(visits) != len(tc.Visits) {
				t.Fatalf("visit rows = %d, %v, want %d", len(visits), err, len(tc.Visits))
			}
			for i, want := range tc.Visits {
				visit := visits[i]
				want.Assert(t, visit)
				if visit.ID <= 0 || visit.ShortURLID != link.ID ||
					!visit.CreatedAt.Equal(fixtures.FrozenNow) || !visit.UpdatedAt.Equal(fixtures.FrozenNow) {
					t.Errorf("visit %d has unexpected IDs or timestamps: %+v", i, visit)
				}
				nulls := map[string]*string{
					"ip_address": want.IPAddress, "operating_system": want.OperatingSystem,
					"operating_system_version": want.OperatingSystemVersion, "browser": want.Browser,
					"browser_version": want.BrowserVersion, "referer_url": want.RefererURL, "device_type": want.DeviceType,
				}
				for column, value := range nulls {
					isNull, err := db.Table("short_url_visits").Where("id", "=", visit.ID).WhereNull(column).Exists(ctx)
					if err != nil || isNull != (value == nil) {
						t.Errorf("visit %d: %s IS NULL = %v, %v, want %v", i, column, isNull, err, value == nil)
					}
				}
				parent, err := laravelshorturl.ShortURLForVisit(ctx, visit)
				if err != nil || !reflect.DeepEqual(parent, stored) {
					t.Errorf("ShortURLForVisit(%d) = %+v, %v, want %+v", visit.ID, parent, err, stored)
				}
				fake.AssertDispatched[laravelshorturl.ShortURLVisited](func(e laravelshorturl.ShortURLVisited) bool {
					return e.ShortURL.ID == link.ID && reflect.DeepEqual(e.Visit, visit)
				})
			}
		})
	}
}

type conformanceAgent struct {
	seen []string
}

func (driver *conformanceAgent) Parse(ua string) shorturl.UserAgentInfo {
	driver.seen = append(driver.seen, ua)
	return shorturl.UserAgentInfo{Browser: "Configured browser"}
}

func TestAdapterConfiguredDependencies(t *testing.T) {
	driver := &conformanceAgent{}
	generator := &sequenceGenerator{keys: []string{"configured"}}
	client := testApp(t, func(cfg *laravelshorturl.Config) {
		cfg.UserAgentDriver = driver
		cfg.KeyGenerator = generator
	})
	ctx := client.Context()
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		t.Fatal(err)
	}
	link, err := builder.DestinationURL(destination).Make(ctx)
	if err != nil || link.URLKey != "configured" || len(generator.keys) != 0 {
		t.Fatalf("Make = %+v, %v, want configured generator's key", link, err)
	}
	res, err := laravelshorturl.From(ctx).Resolve(ctx, link.URLKey, shorturl.VisitInput{UserAgent: "configured test agent"})
	if err != nil || fixture.Or(res.Visit.Browser, "") != "Configured browser" ||
		!reflect.DeepEqual(driver.seen, []string{"configured test agent"}) {
		t.Fatalf("Resolve = %+v, %v, driver inputs = %v", res, err, driver.seen)
	}
	if _, err := laravelshorturl.FindByKey(ctx, "missing"); !errors.Is(err, shorturl.ErrNotFound) {
		t.Errorf("FindByKey(missing) = %v, want ErrNotFound", err)
	}
}
