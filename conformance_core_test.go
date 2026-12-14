package shorturl_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url"
	fixture "github.com/bowerbird-si/laravel-go-short-url/internal/conformancetest"
)

func TestCoreConfigDefaultsMatchPHPFixtures(t *testing.T) {
	cfg := shorturl.DefaultConfig()
	fields := cfg.Tracking.Fields
	got := map[string]any{
		"prefix":                           cfg.Prefix,
		"default_url":                      cfg.DefaultURL,
		"forward_query_params":             cfg.ForwardQueryParams,
		"enforce_https":                    cfg.EnforceHTTPS,
		"allowed_url_schemes":              cfg.AllowedURLSchemes,
		"key_length":                       cfg.KeyLength,
		"key_salt":                         cfg.KeySalt,
		"alphabet":                         cfg.Alphabet,
		"tracking.default_enabled":         cfg.Tracking.DefaultEnabled,
		"tracking.fields.ip_address":       fields.IPAddress,
		"tracking.fields.operating_system": fields.OperatingSystem,
		"tracking.fields.operating_system_version": fields.OperatingSystemVersion,
		"tracking.fields.browser":                  fields.Browser,
		"tracking.fields.browser_version":          fields.BrowserVersion,
		"tracking.fields.referer_url":              fields.RefererURL,
		"tracking.fields.device_type":              fields.DeviceType,
	}
	defaults := fixture.Load[fixture.Defaults](t, ".", "config-defaults.json")
	for _, tc := range defaults.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			switch tc.Key {
			case "connection", "middleware", "disable_default_route":
				// These defaults are asserted by the adapter suite.
				return
			case "validate_config":
				// PHP defaults validation off. Go validates at both core entry points.
				fixture.AssertJSON(t, false, tc.Expected)
				invalid := cfg
				invalid.KeyLength = 2
				store := shorturl.NewMemoryStore()
				if _, err := shorturl.NewBuilder(store, invalid); !errors.Is(err, shorturl.ErrInvalidConfig) {
					t.Errorf("NewBuilder accepted invalid config: %v", err)
				}
				if _, err := shorturl.NewResolver(store, invalid); !errors.Is(err, shorturl.ErrInvalidConfig) {
					t.Errorf("NewResolver accepted invalid config: %v", err)
				}
			case "default_url":
				// PHP null maps to the empty Go string.
				var want *string
				if err := json.Unmarshal(tc.Expected, &want); err != nil {
					t.Fatal(err)
				}
				if cfg.DefaultURL != fixture.Or(want, "") {
					t.Errorf("DefaultURL = %q, want %q", cfg.DefaultURL, fixture.Or(want, ""))
				}
			default:
				value, ok := got[tc.Key]
				if !ok {
					t.Fatalf("unknown config setting %s", tc.Key)
				}
				fixture.AssertJSON(t, value, tc.Expected)
			}
			delete(got, tc.Key)
		})
	}
	if len(got) != 0 {
		t.Errorf("core defaults missing fixture coverage: %v", got)
	}
}

func applyConfigOverrides(t *testing.T, cfg shorturl.Config, raw json.RawMessage) shorturl.Config {
	t.Helper()
	// Pointers distinguish an omitted value from an explicit null for nullable strings.
	prefix, defaultURL := &cfg.Prefix, &cfg.DefaultURL
	overrides := struct {
		Prefix             *string   `json:"prefix"`
		DefaultURL         *string   `json:"default_url"`
		ForwardQueryParams *bool     `json:"forward_query_params"`
		EnforceHTTPS       *bool     `json:"enforce_https"`
		KeyLength          *int      `json:"key_length"`
		KeySalt            *string   `json:"key_salt"`
		AllowedURLSchemes  *[]string `json:"allowed_url_schemes"`
	}{prefix, defaultURL, &cfg.ForwardQueryParams, &cfg.EnforceHTTPS, &cfg.KeyLength, &cfg.KeySalt, &cfg.AllowedURLSchemes}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&overrides); err != nil {
		t.Fatal(err)
	}
	cfg.Prefix = fixture.Or(overrides.Prefix, "")
	cfg.DefaultURL = fixture.Or(overrides.DefaultURL, "")
	return cfg
}

func TestCoreConfigValidationMatchPHPFixtures(t *testing.T) {
	cases := fixture.Load[struct {
		Cases []struct {
			ID        string          `json:"id"`
			Overrides json.RawMessage `json:"overrides"`
			Valid     bool            `json:"valid"`
			Error     *string         `json:"error"`
		} `json:"cases"`
	}](t, ".", "config-validation.json")
	diagnostics := map[string]string{
		"The short-url.key_length field must be at least 3.":   "key length",
		"The short-url.key_salt field is required.":            "key salt",
		"The short-url.allowed_url_schemes field is required.": "allowed schemes",
	}
	if len(cases.Cases) != 7 {
		t.Fatalf("validation cases = %d, want 7", len(cases.Cases))
	}
	for _, tc := range cases.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			cfg := applyConfigOverrides(t, shorturl.DefaultConfig(), tc.Overrides)
			err := cfg.Validate()
			if tc.Valid {
				if err != nil || tc.Error != nil {
					t.Fatalf("valid configuration: Go error = %v, PHP error = %v", err, tc.Error)
				}
				return
			}
			phpError := fixture.Or(tc.Error, "")
			field, ok := diagnostics[phpError]
			if !ok || !errors.Is(err, shorturl.ErrInvalidConfig) || !strings.Contains(err.Error(), field) {
				t.Fatalf("Validate() = %v, want invalid config for PHP error %q", err, phpError)
			}
		})
	}
}

type builderFixtures struct {
	FrozenNow   time.Time `json:"frozen_now"`
	AppURL      string    `json:"app_url"`
	DefaultURL  string    `json:"default_url"`
	PrefixCases []struct {
		ID       string  `json:"id"`
		Input    *string `json:"input"`
		Expected *string `json:"expected"`
	} `json:"prefix_cases"`
	SeedCases []struct {
		ID          string `json:"id"`
		Seed        int64  `json:"seed"`
		Salt        string `json:"salt"`
		KeyLength   int    `json:"key_length"`
		Alphabet    string `json:"alphabet"`
		ExpectedKey string `json:"expected_key"`
	} `json:"hashids_seed_cases"`
	BuilderCases []struct {
		ID     string          `json:"id"`
		Input  builderInput    `json:"input"`
		OK     bool            `json:"ok"`
		Error  *string         `json:"error"`
		Result json.RawMessage `json:"result"`
	} `json:"builder_cases"`
}

type builderInput struct {
	ID                 string          `json:"id"`
	Config             json.RawMessage `json:"config"`
	DestinationURL     *string         `json:"destination_url"`
	URLKey             *string         `json:"url_key"`
	SingleUse          *bool           `json:"single_use"`
	Secure             *bool           `json:"secure"`
	ForwardQueryParams *bool           `json:"forward_query_params"`
	RedirectStatusCode *int            `json:"redirect_status_code"`
	ActivateAt         *time.Time      `json:"activate_at"`
	DeactivateAt       *time.Time      `json:"deactivate_at"`
	GenerateKeyUsing   *int64          `json:"generate_key_using"`
	ExistingURLKey     string          `json:"existing_url_key"`
	fixture.TrackingOptions
}

func TestCorePrefixesMatchPHPFixtures(t *testing.T) {
	cases := fixture.Load[builderFixtures](t, ".", "builder.json").PrefixCases
	if len(cases) != 8 {
		t.Fatalf("prefix cases = %d, want 8", len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			cfg := shorturl.DefaultConfig()
			// PHP's null and empty prefix both map to Go's empty string.
			cfg.Prefix = fixture.Or(tc.Input, "")
			if got, want := cfg.NormalizedPrefix(), fixture.Or(tc.Expected, ""); got != want {
				t.Errorf("NormalizedPrefix() = %q, want %q", got, want)
			}
		})
	}
}

func TestCoreHashidsSeedsMatchPHPFixtures(t *testing.T) {
	cases := fixture.Load[builderFixtures](t, ".", "builder.json").SeedCases
	if len(cases) != 3 {
		t.Fatalf("seed cases = %d, want 3", len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			cfg := shorturl.DefaultConfig()
			cfg.KeySalt, cfg.KeyLength, cfg.Alphabet = tc.Salt, tc.KeyLength, tc.Alphabet
			generator, err := shorturl.NewCryptoKeyGenerator(cfg)
			if err != nil {
				t.Fatal(err)
			}
			got, err := generator.GenerateKeyUsing(tc.Seed)
			if err != nil || got != tc.ExpectedKey {
				t.Fatalf("GenerateKeyUsing(%d) = %q, %v, want %q", tc.Seed, got, err, tc.ExpectedKey)
			}
		})
	}
}

func (in builderInput) apply(b *shorturl.Builder) {
	setFixtureOption(in.DestinationURL, b.DestinationURL)
	setFixtureOption(in.Secure, b.Secure)
	setFixtureOption(in.SingleUse, b.SingleUse)
	setFixtureOption(in.TrackVisits, b.TrackVisits)
	setFixtureOption(in.TrackIPAddress, b.TrackIPAddress)
	setFixtureOption(in.TrackOperatingSystem, b.TrackOperatingSystem)
	setFixtureOption(in.TrackOperatingSystemVersion, b.TrackOperatingSystemVersion)
	setFixtureOption(in.TrackBrowser, b.TrackBrowser)
	setFixtureOption(in.TrackBrowserVersion, b.TrackBrowserVersion)
	setFixtureOption(in.TrackRefererURL, b.TrackRefererURL)
	setFixtureOption(in.TrackDeviceType, b.TrackDeviceType)
	setFixtureOption(in.RedirectStatusCode, b.RedirectStatusCode)
	setFixtureOption(in.ActivateAt, b.ActivateAt)
	setFixtureOption(in.DeactivateAt, b.DeactivateAt)
	setFixtureOption(in.GenerateKeyUsing, b.GenerateKeyUsing)
	setFixtureOption(in.URLKey, b.URLKey)
	b.When(in.ForwardQueryParams != nil, func(b *shorturl.Builder) {
		b.Unless(!*in.ForwardQueryParams, func(b *shorturl.Builder) { b.ForwardQueryParams(true) }).
			When(!*in.ForwardQueryParams, func(b *shorturl.Builder) { b.ForwardQueryParams(false) })
	})
}

func setFixtureOption[T any](value *T, setter func(T) *shorturl.Builder) {
	if value != nil {
		setter(*value)
	}
}

func TestCoreBuilderMatchPHPFixtures(t *testing.T) {
	fixtures := fixture.Load[builderFixtures](t, ".", "builder.json")
	if len(fixtures.BuilderCases) != 22 {
		t.Fatalf("builder cases = %d, want 22", len(fixtures.BuilderCases))
	}
	// Error categories correspond to PHP exceptions. Go exposes stable sentinel errors.
	phpErrors := map[string]error{
		"No destination URL has been set.":                                         shorturl.ErrMissingDestinationURL,
		"The destination URL must begin with an allowed prefix: http://, https://": shorturl.ErrInvalidDestinationURL,
		"The redirect status code must be a valid redirect HTTP status code.":      shorturl.ErrInvalidRedirectStatusCode,
		"The activation date must not be in the past.":                             shorturl.ErrInvalidActivationTime,
		"The deactivation date must not be in the past.":                           shorturl.ErrInvalidDeactivationTime,
		"The deactivation date must not be before the activation date.":            shorturl.ErrInvalidDeactivationTime,
		"A short URL with this key already exists.":                                shorturl.ErrKeyExists,
	}
	for _, tc := range fixtures.BuilderCases {
		t.Run(tc.ID, func(t *testing.T) {
			if tc.Input.ID != tc.ID {
				t.Fatalf("input case ID = %q, want %q", tc.Input.ID, tc.ID)
			}
			cfg := shorturl.DefaultConfig()
			cfg.DefaultURL, cfg.AppURL = fixtures.DefaultURL, fixtures.AppURL
			cfg = applyConfigOverrides(t, cfg, tc.Input.Config)
			store := shorturl.NewMemoryStore()
			ctx := t.Context()
			if key := tc.Input.ExistingURLKey; key != "" {
				err := store.Create(ctx, &shorturl.ShortURL{URLKey: key, DestinationURL: "https://example.com/existing"})
				if err != nil {
					t.Fatal(err)
				}
			}
			b, err := shorturl.NewBuilder(store, cfg, shorturl.WithClock(func() time.Time { return fixtures.FrozenNow }))
			if err != nil {
				t.Fatal(err)
			}

			// These PHP cases start with a fresh builder. Check the same baseline
			// after explicitly clearing dirty options and a pending validation error.
			b.DestinationURL("https://example.com/dirty").URLKey("dirty").
				SingleUse(true).Secure(false).ForwardQueryParams(true).TrackVisits(false).
				TrackIPAddress(false).TrackBrowser(false).RedirectStatusCode(307).
				GenerateKeyUsing(-1).BeforeCreate(func(*shorturl.ShortURL) { t.Error("stale callback ran") })
			b.ResetOptions()
			tc.Input.apply(b)
			callbackCalls := 0
			b.BeforeCreate(func(candidate *shorturl.ShortURL) {
				callbackCalls++
				fixture.AssertJSON(t, builderAttributes(candidate), tc.Result)
				candidate.CreatedAt = fixtures.FrozenNow
			})
			if tc.OK {
				preview, err := b.ToRecord()
				if err != nil || preview.ID != 0 || callbackCalls != 0 {
					t.Fatalf("ToRecord = %+v, %v, callback calls = %d", preview, err, callbackCalls)
				}
				fixture.AssertJSON(t, builderAttributes(preview), tc.Result)
			}

			record, err := b.Make(ctx)
			if !tc.OK {
				want := phpErrors[fixture.Or(tc.Error, "")]
				if want == nil || !errors.Is(err, want) || record != nil || callbackCalls != 0 {
					t.Fatalf("Make = %+v, %v, callback calls = %d, want %v", record, err, callbackCalls, want)
				}
				fixture.AssertJSON(t, record, tc.Result)
				return
			}
			if err != nil || record == nil || tc.Error != nil || callbackCalls != 1 {
				t.Fatalf("Make = %+v, %v, callback calls = %d, want one saved record", record, err, callbackCalls)
			}
			fixture.AssertJSON(t, builderAttributes(record), tc.Result)
			persisted, err := store.FindByKey(ctx, record.URLKey)
			if err != nil || record.ID <= 0 || !record.CreatedAt.Equal(fixtures.FrozenNow) || !reflect.DeepEqual(record, persisted) {
				t.Fatalf("stored record = %+v, %v, want %+v with callback timestamp", persisted, err, record)
			}
		})
	}
}

func builderAttributes(r *shorturl.ShortURL) map[string]any {
	return map[string]any{
		"destination_url": r.DestinationURL, "default_short_url": r.DefaultShortURL, "url_key": r.URLKey,
		"single_use": r.SingleUse, "forward_query_params": r.ForwardQueryParams, "track_visits": r.TrackVisits,
		"redirect_status_code": r.RedirectStatusCode, "track_ip_address": r.TrackIPAddress,
		"track_operating_system": r.TrackOperatingSystem, "track_operating_system_version": r.TrackOperatingSystemVersion,
		"track_browser": r.TrackBrowser, "track_browser_version": r.TrackBrowserVersion,
		"track_referer_url": r.TrackRefererURL, "track_device_type": r.TrackDeviceType,
		"activated_at": r.ActivatedAt, "deactivated_at": r.DeactivatedAt,
		"tracking_enabled": r.TrackingEnabled(), "tracking_fields": r.TrackingFields(),
	}
}

func TestCoreResolverAndUserAgentMatchPHPFixtures(t *testing.T) {
	fixtures := fixture.Load[fixture.Redirects](t, ".", "resolver-and-redirect.json")
	t.Run("device_type_constants", func(t *testing.T) {
		got := map[string]string{
			"mobile": shorturl.DeviceTypeMobile, "desktop": shorturl.DeviceTypeDesktop,
			"tablet": shorturl.DeviceTypeTablet, "robot": shorturl.DeviceTypeRobot,
		}
		if !reflect.DeepEqual(got, fixtures.DeviceTypeConstants) {
			t.Errorf("device constants = %v, want %v", got, fixtures.DeviceTypeConstants)
		}
	})
	if len(fixtures.UserAgentCases) != 8 || len(fixtures.RedirectCases) != 17 {
		t.Fatalf("user agents = %d, redirects = %d, want 8 and 17", len(fixtures.UserAgentCases), len(fixtures.RedirectCases))
	}
	driver := shorturl.DefaultUserAgentDriver{}
	for _, tc := range fixtures.UserAgentCases {
		t.Run(tc.ID, func(t *testing.T) {
			got := driver.Parse(fixture.Or(tc.UserAgent, ""))
			want := shorturl.UserAgentInfo{
				OperatingSystem:        fixture.Or(tc.OperatingSystem, ""),
				OperatingSystemVersion: fixture.Or(tc.OperatingSystemVersion, ""),
				Browser:                fixture.Or(tc.Browser, ""),
				BrowserVersion:         fixture.Or(tc.BrowserVersion, ""),
				DeviceType:             fixture.Or(tc.DeviceType, ""),
			}
			if got != want {
				t.Errorf("Parse(%q) = %+v, want %+v", fixture.Or(tc.UserAgent, ""), got, want)
			}
		})
	}
	for _, tc := range fixtures.RedirectCases {
		t.Run(tc.ID, func(t *testing.T) {
			ctx := t.Context()
			store := shorturl.NewMemoryStore()
			var id int64
			if tc.Input.ShortURL != nil {
				record := tc.Input.ShortURL.Record()
				if err := store.Create(ctx, record); err != nil {
					t.Fatal(err)
				}
				id = record.ID
			}
			var events []shorturl.ShortURLVisit
			cfg := shorturl.DefaultConfig()
			resolver, err := shorturl.NewResolver(store, cfg,
				shorturl.WithResolverClock(func() time.Time { return fixtures.FrozenNow }),
				shorturl.WithUserAgentDriver(driver),
				shorturl.WithVisitedHook(func(_ context.Context, link *shorturl.ShortURL, visit *shorturl.ShortURLVisit) error {
					if link.ID != id || visit.ShortURLID != id {
						t.Errorf("event link = %d, visit link = %d, want %d", link.ID, visit.ShortURLID, id)
					}
					events = append(events, *visit)
					return nil
				}),
			)
			if err != nil {
				t.Fatal(err)
			}
			if tc.ID != tc.Input.ID || len(tc.Responses) != tc.RequestCount() {
				t.Fatal("inconsistent redirect fixture")
			}
			path, err := url.ParseRequestURI(tc.Input.Request.Path)
			if err != nil {
				t.Fatal(err)
			}
			key := strings.TrimPrefix(path.Path, "/"+cfg.NormalizedPrefix()+"/")
			input := shorturl.VisitInput{
				IPAddress: tc.Input.Request.IP, RawQuery: path.RawQuery,
				UserAgent: tc.Input.Request.UserAgent, RefererURL: tc.Input.Request.Referer,
			}
			for i, want := range tc.Responses {
				res, err := resolver.Resolve(ctx, key, input)
				if want.Status == http.StatusNotFound {
					assertMissingResolution(t, tc.ID, res, err)
					if want.Location != nil {
						t.Fatalf("response %d: unexpected PHP Location %q", i, *want.Location)
					}
					continue
				}
				if err != nil || res.StatusCode != want.Status || res.RedirectURL != fixture.Or(want.Location, "") ||
					res.ShortURL.ID != id || res.Visit.ShortURLID != id {
					t.Fatalf("response %d = %+v, %v, want status %d and Location %q", i, res, err, want.Status, fixture.Or(want.Location, ""))
				}
			}
			count, err := store.VisitCount(ctx, id)
			if err != nil || count != tc.VisitCount {
				t.Fatalf("visit count = %d, %v, want %d", count, err, tc.VisitCount)
			}
			visits, err := store.Visits(ctx, id)
			if err != nil || len(visits) != len(tc.Visits) {
				t.Fatalf("visit rows = %d, %v, want %d", len(visits), err, len(tc.Visits))
			}
			for i, want := range tc.Visits {
				want.Assert(t, visits[i])
			}
			if len(events) != tc.EventsDispatched || !reflect.DeepEqual(events, visits) && len(visits) > 0 {
				t.Errorf("visited hook received %d events, want %d matching committed visits", len(events), tc.EventsDispatched)
			}
		})
	}
}

func assertMissingResolution(t *testing.T, id string, res *shorturl.Resolution, err error) {
	t.Helper()
	want := map[string]error{
		"redirect-missing-key-404":                                 shorturl.ErrNotFound,
		"redirect-before-activated-at-404":                         shorturl.ErrNotActivated,
		"redirect-after-deactivated-at-404":                        shorturl.ErrDeactivated,
		"redirect-single-use-first-then-404":                       shorturl.ErrSingleUseExhausted,
		"redirect-single-use-without-tracking-still-blocks-second": shorturl.ErrSingleUseExhausted,
	}[id]
	if res != nil || want == nil || !errors.Is(err, want) {
		t.Fatalf("denied Resolve = %+v, %v, want %v", res, err, want)
	}
}
