package shorturl

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func resolverForTest(t *testing.T, store Store, opts ...ResolverOption) *Resolver {
	t.Helper()
	opts = append([]ResolverOption{WithResolverClock(func() time.Time { return testTime })}, opts...)
	resolver, err := NewResolver(store, DefaultConfig(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	return resolver
}

func TestResolverSingleUseRace(t *testing.T) {
	store := NewMemoryStore()
	b := builderForTest(t, store, DefaultConfig())
	link, err := b.DestinationURL("https://example.com").URLKey("race").SingleUse(true).TrackVisits(false).Make(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	resolver := resolverForTest(t, store)
	start := make(chan struct{})
	errs := make(chan error, 20)
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			<-start
			_, err := resolver.Resolve(t.Context(), link.URLKey, VisitInput{IPAddress: "192.0.2.10"})
			errs <- err
		})
	}
	close(start)
	group.Wait()
	close(errs)
	var successes, exhausted int
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrSingleUseExhausted):
			exhausted++
		default:
			t.Errorf("Resolve: %v", err)
		}
	}
	visits, err := store.Visits(t.Context(), link.ID)
	if successes != 1 || exhausted != 19 || err != nil || len(visits) != 1 || visits[0].IPAddress != nil {
		t.Fatalf("successes=%d exhausted=%d visits=%+v err=%v", successes, exhausted, visits, err)
	}
}

func TestResolverWindowBoundaries(t *testing.T) {
	store := NewMemoryStore()
	expires := testTime.Add(time.Hour)
	link := &ShortURL{
		DestinationURL: "https://example.com", URLKey: "window", RedirectStatusCode: 307,
		ActivatedAt: testTime, DeactivatedAt: &expires,
	}
	if err := store.Create(t.Context(), link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		at   time.Time
		want error
	}{
		{"before activation", testTime.Add(-time.Nanosecond), ErrNotActivated},
		{"activation", testTime, nil},
		{"expiration", expires, nil},
		{"after expiration", expires.Add(time.Nanosecond), ErrDeactivated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolver := resolverForTest(t, store, WithResolverClock(func() time.Time { return tc.at }))
			result, err := resolver.Resolve(t.Context(), link.URLKey, VisitInput{})
			if !errors.Is(err, tc.want) {
				t.Fatalf("Resolve = %v, want %v", err, tc.want)
			}
			if err == nil && (result.Visit.VisitedAt != tc.at || result.StatusCode != 307 || result.RedirectURL != link.DestinationURL) {
				t.Fatalf("unexpected resolution: %+v", result)
			}
		})
	}
	if _, err := resolverForTest(t, store).Resolve(t.Context(), "absent", VisitInput{}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	count, err := store.VisitCount(t.Context(), link.ID)
	if err != nil || count != 2 {
		t.Fatalf("VisitCount = %d, %v", count, err)
	}
}

func TestResolverValidationBeforeClaimCommit(t *testing.T) {
	for _, tc := range []struct {
		name, destination, query string
		status                   int
		want                     error
	}{
		{"invalid persisted destination", "javascript:alert(1)", "", 301, ErrInvalidDestinationURL},
		{"invalid forwarded query", "https://example.com", "x=%", 301, ErrInvalidQuery},
		{"invalid persisted status", "https://example.com", "", 0, ErrInvalidRedirectStatusCode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMemoryStore()
			record := &ShortURL{
				URLKey: "key", DestinationURL: tc.destination, RedirectStatusCode: tc.status,
				ForwardQueryParams: true, SingleUse: true,
			}
			if err := store.Create(t.Context(), record); err != nil {
				t.Fatal(err)
			}
			resolver := resolverForTest(t, store)
			if _, err := resolver.Resolve(t.Context(), "key", VisitInput{RawQuery: tc.query}); !errors.Is(err, tc.want) {
				t.Fatalf("Resolve = %v, want %v", err, tc.want)
			}
			if count, err := store.VisitCount(t.Context(), record.ID); err != nil || count != 0 {
				t.Fatalf("VisitCount = %d, %v", count, err)
			}
		})
	}
}

type userAgentFunc func(string) UserAgentInfo

func (f userAgentFunc) Parse(agent string) UserAgentInfo { return f(agent) }

func TestResolverTrackingPrivacy(t *testing.T) {
	for _, tc := range []struct {
		name           string
		track, trackIP bool
		ip             string
	}{
		{"all enabled", true, true, "192.0.2.10"},
		{"IP off", true, false, "198.51.100.20"},
		{"tracking off", false, true, "203.0.113.30"},
		{"IPv6 enabled", true, true, "2001:db8::1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMemoryStore()
			b := builderForTest(t, store, DefaultConfig())
			record, err := b.DestinationURL("https://example.com").URLKey("privacy").
				TrackVisits(tc.track).TrackIPAddress(tc.trackIP).TrackBrowserVersion(false).Make(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			r := resolverForTest(t, store, WithUserAgentDriver(userAgentFunc(func(string) UserAgentInfo {
				if !tc.track {
					t.Error("disabled tracking invoked the agent driver")
				}
				return UserAgentInfo{
					OperatingSystem: "OS", OperatingSystemVersion: "1",
					Browser: "Browser\r\n", BrowserVersion: "2", DeviceType: DeviceTypeDesktop,
				}
			})))
			result, err := r.Resolve(t.Context(), record.URLKey, VisitInput{
				IPAddress: tc.ip, UserAgent: "test", RefererURL: "\x00" + strings.Repeat("é", 200) + "\r\n",
			})
			if err != nil {
				t.Fatal(err)
			}
			v := result.Visit
			if tc.track && tc.trackIP {
				if v.IPAddress == nil || *v.IPAddress != tc.ip {
					t.Fatalf("IPAddress = %v", v.IPAddress)
				}
			} else if v.IPAddress != nil {
				t.Fatal("address retained with tracking disabled")
			}
			if tc.track {
				if v.OperatingSystem == nil || *v.OperatingSystem != "OS" ||
					v.OperatingSystemVersion == nil || *v.OperatingSystemVersion != "1" ||
					v.DeviceType == nil || *v.DeviceType != DeviceTypeDesktop ||
					v.Browser == nil || *v.Browser != "Browser" || v.BrowserVersion != nil ||
					v.RefererURL == nil || len(*v.RefererURL) != 254 || !utf8.ValidString(*v.RefererURL) {
					t.Fatalf("invalid visit metadata: %+v", v)
				}
			} else if v.OperatingSystem != nil || v.OperatingSystemVersion != nil || v.DeviceType != nil ||
				v.Browser != nil || v.BrowserVersion != nil || v.RefererURL != nil {
				t.Fatalf("metadata retained with tracking disabled: %+v", v)
			}
		})
	}
}

func TestResolverVisitedHook(t *testing.T) {
	store := NewMemoryStore()
	record, err := builderForTest(t, store, DefaultConfig()).DestinationURL("https://example.com?old=1#fragment").
		URLKey("hook").ForwardQueryParams(true).SingleUse(true).Make(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	hookErr := errors.New("hook error")
	resolver := resolverForTest(t, store,
		WithUserAgentDriver(userAgentFunc(func(string) UserAgentInfo {
			return UserAgentInfo{OperatingSystem: "OS", OperatingSystemVersion: "1", DeviceType: DeviceTypeRobot}
		})),
		WithVisitedHook(func(ctx context.Context, link *ShortURL, visit *ShortURLVisit) error {
			count, err := store.VisitCount(ctx, link.ID)
			if err != nil || count != 1 || visit.ID == 0 || visit.VisitedAt != testTime || link.ID != record.ID {
				t.Fatalf("hook ran before persistence: count=%d visit=%+v link=%+v err=%v", count, visit, link, err)
			}
			link.DestinationURL = "https://mutated.example"
			visit.IPAddress = nil
			return hookErr
		}),
	)
	result, err := resolver.Resolve(t.Context(), record.URLKey, VisitInput{RawQuery: "dup=a&dup=b"})
	if !errors.Is(err, hookErr) || result == nil || result.RedirectURL != "https://example.com?old=1&dup=a&dup=b#fragment" ||
		result.ShortURL.DestinationURL != record.DestinationURL || result.Visit.OperatingSystem != nil || result.Visit.OperatingSystemVersion != nil ||
		result.Visit.IPAddress != nil {
		t.Fatalf("Resolve result = %+v, %v", result, err)
	}
	if _, err := resolver.Resolve(t.Context(), record.URLKey, VisitInput{}); !errors.Is(err, ErrSingleUseExhausted) {
		t.Fatalf("committed claim accepted again: %v", err)
	}
}

func TestResolverInvalidOptions(t *testing.T) {
	if _, err := NewResolver((*MemoryStore)(nil), DefaultConfig()); !errors.Is(err, ErrNilStore) {
		t.Fatal(err)
	}
	if _, err := NewResolver(NewMemoryStore(), Config{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatal(err)
	}
	if _, err := NewResolver(NewMemoryStore(), DefaultConfig(), WithUserAgentDriver(nil)); !errors.Is(err, ErrInvalidConfig) {
		t.Fatal(err)
	}
}

func TestResolverBoundsMetadataBeforeProcessing(t *testing.T) {
	ctx := t.Context()
	store := NewMemoryStore()
	link := &ShortURL{
		URLKey: "bounded", DestinationURL: "https://example.com", RedirectStatusCode: 302,
		TrackVisits: true, TrackIPAddress: true, TrackRefererURL: true, TrackBrowser: true,
	}
	if err := store.Create(ctx, link); err != nil {
		t.Fatal(err)
	}
	driver := userAgentFunc(func(input string) UserAgentInfo {
		if input != strings.Repeat("x", 1024) {
			t.Errorf("driver received %d bytes", len(input))
		}
		return UserAgentInfo{Browser: "Example"}
	})
	resolver, err := NewResolver(store, DefaultConfig(), WithUserAgentDriver(driver))
	if err != nil {
		t.Fatal(err)
	}
	result, err := resolver.Resolve(ctx, link.URLKey, VisitInput{
		UserAgent:  strings.Repeat("x", 1024) + "extra",
		IPAddress:  strings.Repeat("\x00", 128) + "192.0.2.10",
		RefererURL: strings.Repeat("\x00", 4096) + "https://example.com/referrer",
	})
	if err != nil || result.Visit.IPAddress != nil || result.Visit.RefererURL != nil ||
		result.Visit.Browser == nil || *result.Visit.Browser != "Example" {
		t.Fatalf("resolution = %+v, %v", result, err)
	}
}
