package laravelshorturl_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	return openSQLite(t, db.Config{URL: "sqlite:" + path})
}

func openSQLite(t *testing.T, cfg db.Config) *db.DB {
	t.Helper()
	conn, err := db.Open(cfg, sqlite.Driver)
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
	for _, want := range []int{3, 0} {
		if ran, err := migrator.Migrate(ctx); ran != want || err != nil {
			t.Fatalf("migrate = %d, %v; want %d", ran, err, want)
		}
	}
	for table, want := range map[string][]string{
		"short_urls": {
			"id", "destination_url", "url_key", "default_short_url", "single_use", "forward_query_params", "track_visits",
			"redirect_status_code", "track_ip_address", "track_operating_system", "track_operating_system_version",
			"track_browser", "track_browser_version", "track_referer_url", "track_device_type", "activated_at",
			"deactivated_at", "created_at", "updated_at", "consumed_at",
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

	_, _, err = store.ClaimAndRecordVisit(ctx, record.URLKey, nil, func(_ *shorturl.ShortURL, now time.Time) (*shorturl.ShortURLVisit, error) {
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
					route.Get("/custom/{shortURLKey}/visit", laravelshorturl.Handler)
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
				httpClient.Get("/custom/link/visit").AssertStatus(http.StatusMovedPermanently).AssertHeader("Location", destination)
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
		{"a~b", "a%7Eb", 301, false},
		{"tilde~alias", "tilde~alias", 301, false},
		{strings.Repeat("x", 255), strings.Repeat("x", 255), 301, false},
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
	httpClient.Get("/short/single").AssertStatus(http.StatusNotFound).AssertHeader("Cache-Control", "no-store")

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

func TestSingleUseClaimSurvivesVisitCleanup(t *testing.T) {
	var queries []string
	conn := openSQLite(t, db.Config{URL: "sqlite::memory:", Listener: func(_ context.Context, query db.ExecutedQuery) {
		queries = append(queries, query.SQL)
	}})
	ctx := conn.Context(t.Context())
	migrator := db.Migrator{DB: conn, Migrations: laravelshorturl.Migrations()}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	store := &laravelshorturl.DBStore{}
	link := &shorturl.ShortURL{URLKey: "single", DestinationURL: destination, SingleUse: true}
	if err := store.Create(ctx, link); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	buildVisit := func(_ *shorturl.ShortURL, now time.Time) (*shorturl.ShortURLVisit, error) {
		return &shorturl.ShortURLVisit{VisitedAt: now}, nil
	}
	// Fresh single-use link records consumed_at atomically and survives visit cleanup.
	fresh := &shorturl.ShortURL{URLKey: "fresh-single", DestinationURL: destination, SingleUse: true}
	if err := store.Create(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ClaimAndRecordVisit(ctx, fresh.URLKey, func() time.Time { return now }, buildVisit); err != nil {
		t.Fatal(err)
	}
	const update = `update "short_urls" set "consumed_at" = ? where "id" = ? and "consumed_at" is null`
	if !slices.Contains(queries, update) {
		t.Fatalf("missing conditional update %q in %v", update, queries)
	}
	freshRow, err := db.Table("short_urls").Where("id", "=", fresh.ID).First[struct{ ConsumedAt *time.Time }](ctx)
	if err != nil || freshRow.ConsumedAt == nil || !freshRow.ConsumedAt.Equal(now) {
		t.Fatalf("consumed_at = %v, %v", freshRow.ConsumedAt, err)
	}
	if _, err := db.Table("short_url_visits").Where("short_url_id", "=", fresh.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ClaimAndRecordVisit(ctx, fresh.URLKey, time.Now, buildVisit); !errors.Is(err, shorturl.ErrSingleUseExhausted) {
		t.Fatalf("claim after visit cleanup = %v", err)
	}

	// Imported link with a legacy visit and NULL consumed_at persists consumed_at
	// on first rejected claim so subsequent visit cleanup cannot reopen it.
	visits := db.Table("short_url_visits").Where("short_url_id", "=", link.ID)
	if err := visits.Insert(ctx, db.Values{"short_url_id": link.ID, "visited_at": now}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ClaimAndRecordVisit(ctx, link.URLKey, func() time.Time { return now }, buildVisit); !errors.Is(err, shorturl.ErrSingleUseExhausted) {
		t.Fatalf("claim with legacy visit = %v", err)
	}
	if _, err := visits.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ClaimAndRecordVisit(ctx, link.URLKey, time.Now, buildVisit); !errors.Is(err, shorturl.ErrSingleUseExhausted) {
		t.Fatalf("legacy claim after visit cleanup = %v; want ErrSingleUseExhausted", err)
	}
}

func TestUpgradeMigrationBackfillsLegacyConsumedAt(t *testing.T) {
	conn := sqliteDB(t, ":memory:")
	ctx := conn.Context(t.Context())
	all := laravelshorturl.Migrations()
	// Run only the original two migrations (matching PHP / pre-upgrade schema).
	if ran, err := (db.Migrator{DB: conn, Migrations: all[:2]}).Migrate(ctx); ran != 2 || err != nil {
		t.Fatalf("initial migrate = %d, %v", ran, err)
	}
	visitedAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	id, err := db.Table("short_urls").InsertGetID(ctx, db.Values{
		"destination_url":   destination,
		"url_key":           "legacy-one",
		"default_short_url": "https://example.test/short/legacy-one",
		"single_use":        true,
		"track_visits":      false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("short_url_visits").Insert(ctx, db.Values{
		"short_url_id": id,
		"visited_at":   visitedAt,
	}); err != nil {
		t.Fatal(err)
	}

	// Apply the upgrade migration and verify consumed_at is added and backfilled.
	if ran, err := (db.Migrator{DB: conn, Migrations: all}).Migrate(ctx); ran != 1 || err != nil {
		t.Fatalf("upgrade migrate = %d, %v", ran, err)
	}
	row, err := db.Table("short_urls").Where("id", "=", id).First[struct{ ConsumedAt *time.Time }](ctx)
	if err != nil || row.ConsumedAt == nil || !row.ConsumedAt.Equal(visitedAt) {
		t.Fatalf("backfilled consumed_at = %v, %v; want %v", row.ConsumedAt, err, visitedAt)
	}
	// Deleting visits after migration must keep the single-use link exhausted.
	if _, err := db.Table("short_url_visits").Where("short_url_id", "=", id).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	store := &laravelshorturl.DBStore{}
	_, _, err = store.ClaimAndRecordVisit(ctx, "legacy-one", time.Now, func(_ *shorturl.ShortURL, now time.Time) (*shorturl.ShortURLVisit, error) {
		return &shorturl.ShortURLVisit{VisitedAt: now}, nil
	})
	if !errors.Is(err, shorturl.ErrSingleUseExhausted) {
		t.Fatalf("post-upgrade claim after cleanup = %v; want ErrSingleUseExhausted", err)
	}
}

func TestCustomRouteMiddleSegmentEncodedKeys(t *testing.T) {
	options := appOptions(t)
	options.Packages = []laravel.Package{laravelshorturl.New(func(cfg *laravelshorturl.Config) {
		cfg.DisableDefaultRoute = true
	})}
	options.Routes.Bare = func(route *routing.Router, _ *config.Config) {
		route.Get("/custom/{shortURLKey}/visit", laravelshorturl.Handler).Name("short-url.custom")
	}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()
	ctx := client.Context()

	makeLink(t, ctx, "two words", "https://example.com/space", nil)
	makeLink(t, ctx, "two+words", "https://example.com/plus", nil)
	makeLink(t, ctx, "a~b", "https://example.com/tilde", nil)

	httpClient := client.WithoutRedirects()
	httpClient.Get("/custom/two+words/visit").
		AssertStatus(http.StatusMovedPermanently).
		AssertHeader("Location", "https://example.com/space")
	httpClient.Get("/custom/two%2Bwords/visit").
		AssertStatus(http.StatusMovedPermanently).
		AssertHeader("Location", "https://example.com/plus")
	httpClient.Get("/custom/a%7Eb/visit").
		AssertStatus(http.StatusMovedPermanently).
		AssertHeader("Location", "https://example.com/tilde")
}

func TestDBStoreChecksTimeAfterLock(t *testing.T) {
	conn := openSQLite(t, db.Config{URL: "sqlite::memory:", MaxConnections: 1})
	ctx, cancel := context.WithTimeout(conn.Context(t.Context()), 5*time.Second)
	defer cancel()
	migrator := db.Migrator{DB: conn, Migrations: laravelshorturl.Migrations()}
	if _, err := migrator.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	store := &laravelshorturl.DBStore{}
	expiry := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	link := &shorturl.ShortURL{URLKey: "expiring", DestinationURL: destination, DeactivatedAt: &expiry}
	if err := store.Create(ctx, link); err != nil {
		t.Fatal(err)
	}

	var expired atomic.Bool
	done := make(chan error, 1)
	if err := db.Transaction(ctx, func(context.Context) error {
		pool := conn.Pool()
		waitCount := pool.Stats().WaitCount
		go func() {
			_, _, err := store.ClaimAndRecordVisit(ctx, link.URLKey, func() time.Time {
				if expired.Load() {
					return expiry.Add(time.Second)
				}
				return expiry.Add(-time.Second)
			}, func(*shorturl.ShortURL, time.Time) (*shorturl.ShortURLVisit, error) {
				t.Error("visit callback ran after expiry")
				return &shorturl.ShortURLVisit{}, nil
			})
			done <- err
		}()
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		// The immediate SQLite transaction holds the only pooled connection.
		for pool.Stats().WaitCount == waitCount {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
		expired.Store(true)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, shorturl.ErrDeactivated) {
		t.Fatalf("claim = %v, want ErrDeactivated", err)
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
	httpClient.Get("/short/window").AssertStatus(http.StatusNotFound).AssertHeader("Cache-Control", "no-store")
	for _, instant := range []time.Time{activation, expiry} {
		now = instant
		httpClient.Get("/short/window").AssertStatus(http.StatusMovedPermanently).AssertHeader("Cache-Control", "no-store")
	}
	now = expiry.Add(time.Second)
	httpClient.Get("/short/window").AssertStatus(http.StatusNotFound).AssertHeader("Cache-Control", "no-store")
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

func TestDBStoreEnforcesTrackingPolicy(t *testing.T) {
	client := testApp(t)
	ctx := client.Context()
	link := makeLink(t, ctx, "private", destination, func(b *shorturl.Builder) {
		b.TrackIPAddress(false)
	})
	store := laravelshorturl.From(ctx).Store()
	ip := testIP
	_, visit, err := store.ClaimAndRecordVisit(ctx, link.URLKey, nil, func(snapshot *shorturl.ShortURL, now time.Time) (*shorturl.ShortURLVisit, error) {
		snapshot.TrackIPAddress = true
		return &shorturl.ShortURLVisit{IPAddress: &ip, VisitedAt: now}, nil
	})
	if err != nil || visit.IPAddress != nil {
		t.Fatalf("claim = %+v, %v", visit, err)
	}
	null, err := db.Table("short_url_visits").Where("id", "=", visit.ID).WhereNull("ip_address").Exists(ctx)
	if err != nil || !null {
		t.Fatalf("stored IP is SQL NULL = %v, %v", null, err)
	}
}

func TestUnavailableAndMalformedRequests(t *testing.T) {
	client := testApp(t)
	httpClient := client.WithoutRedirects()
	for _, path := range []string{"/short/missing", "/short/%00"} {
		httpClient.Get(path).AssertStatus(http.StatusNotFound).AssertHeader("Cache-Control", "no-store")
	}
	makeLink(t, client.Context(), "forward", destination, func(b *shorturl.Builder) {
		b.ForwardQueryParams(true).SingleUse(true)
	})
	httpClient.Get("/short/forward?x=%ZZ").AssertStatus(http.StatusBadRequest).AssertHeader("Cache-Control", "no-store")
	httpClient.Get("/short/forward?x=valid").AssertStatus(http.StatusMovedPermanently)
}

func TestListenerFailureKeepsCommittedRedirect(t *testing.T) {
	options := appOptions(t)
	options.Packages = []laravel.Package{laravelshorturl.New()}
	calls := 0
	options.Listeners = []laravel.Listener{laravel.Listen(func(context.Context, laravelshorturl.ShortURLVisited) error {
		calls++
		return errors.New("listener failed")
	})}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()
	makeLink(t, client.Context(), "single", destination, func(b *shorturl.Builder) { b.SingleUse(true) })
	httpClient := client.WithoutRedirects()
	httpClient.Get("/short/single").AssertStatus(http.StatusMovedPermanently).
		AssertHeader("Location", destination).AssertHeader("Cache-Control", "no-store")
	httpClient.Get("/short/single").AssertStatus(http.StatusNotFound)
	if calls != 1 {
		t.Fatalf("listener called %d times, want 1", calls)
	}
}

func TestEventWaitsForOuterCommit(t *testing.T) {
	client := testApp(t)
	fake := eventtest.New(client)
	ctx := client.Context()
	link := makeLink(t, ctx, "rollback", destination, func(b *shorturl.Builder) { b.SingleUse(true) })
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
	client.WithoutRedirects().Get("/short/rollback").AssertStatus(http.StatusMovedPermanently)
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
	var queries []string
	options := appOptions(t)
	options.DB = openSQLite(t, db.Config{URL: "sqlite::memory:", Listener: func(_ context.Context, query db.ExecutedQuery) {
		queries = append(queries, query.SQL)
	}})
	options.Packages = []laravel.Package{laravelshorturl.New(func(cfg *laravelshorturl.Config) {
		cfg.KeyGenerator = generator
	})}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()
	ctx := client.Context()
	queries = nil
	if err := db.Transaction(ctx, func(ctx context.Context) error {
		store := laravelshorturl.From(ctx).Store()
		builder, err := laravelshorturl.NewBuilder(ctx)
		if err != nil {
			return err
		}
		fired := false
		record, err := builder.DestinationURL(destination).BeforeCreate(func(record *shorturl.ShortURL) {
			if fired {
				return
			}
			fired = true
			copy := *record
			if err := store.Create(ctx, &copy); err != nil {
				t.Error(err)
			}
		}).Make(ctx)
		if err != nil || record.URLKey != "fresh" || len(generator.keys) != 0 {
			t.Errorf("make after collision = %+v, %v", record, err)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(queries, "rollback to savepoint laravel_2") {
		t.Fatalf("collision did not roll back its savepoint: %v", queries)
	}
	if _, err := laravelshorturl.FindByKey(ctx, "fresh"); err != nil {
		t.Fatal(err)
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
