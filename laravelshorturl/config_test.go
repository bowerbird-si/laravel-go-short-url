package laravelshorturl_test

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/bowerbird-si/laravel-go-short-url"
	"github.com/bowerbird-si/laravel-go-short-url/laravelshorturl"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestEnvironmentConfigurationAndNamedConnection(t *testing.T) {
	options := appOptions(t)
	options.Env = config.NewEnv(map[string]string{
		"APP_ENV":                                  "testing",
		"APP_URL":                                  "https://app.example",
		"SHORT_URL_PREFIX":                         "/links",
		"SHORT_URL_CONNECTION":                     "links",
		"SHORT_URL_DISABLE_DEFAULT_ROUTE":          "true",
		"SHORT_URL_DEFAULT_URL":                    "https://short.example",
		"SHORT_URL_FORWARD_QUERY_PARAMS":           "true",
		"SHORT_URL_ENFORCE_HTTPS":                  "false",
		"SHORT_URL_ALLOWED_URL_SCHEMES":            "https://, http://",
		"SHORT_URL_KEY_LENGTH":                     "7",
		"SHORT_URL_KEY_SALT":                       "example-salt",
		"SHORT_URL_ALPHABET":                       "abcdefghijklmnopqrstuvwxyz",
		"SHORT_URL_MAX_KEY_RETRIES":                "9",
		"SHORT_URL_TRACK_VISITS":                   "false",
		"SHORT_URL_TRACK_IP_ADDRESS":               "false",
		"SHORT_URL_TRACK_OPERATING_SYSTEM":         "false",
		"SHORT_URL_TRACK_OPERATING_SYSTEM_VERSION": "false",
		"SHORT_URL_TRACK_BROWSER":                  "false",
		"SHORT_URL_TRACK_BROWSER_VERSION":          "false",
		"SHORT_URL_TRACK_REFERER_URL":              "false",
		"SHORT_URL_TRACK_DEVICE_TYPE":              "false",
	})
	options.Config = config.FromEnv(options.Env)
	options.Config.Database.Connections = map[string]config.Connection{"links": {URL: "sqlite::memory:"}}
	options.Packages = []laravel.Package{laravelshorturl.New()}
	client := laraveltest.New(t, options)
	client.Command("migrate --database=links").AssertSuccessful()
	ctx := client.Context()
	cfg := laravelshorturl.From(ctx).Config()
	if cfg.AppURL != "https://app.example" || cfg.Prefix != "/links" || cfg.Connection != "links" ||
		!cfg.DisableDefaultRoute || cfg.DefaultURL != "https://short.example" || !cfg.ForwardQueryParams ||
		cfg.EnforceHTTPS || !reflect.DeepEqual(cfg.AllowedURLSchemes, []string{"https://", "http://"}) ||
		cfg.KeyLength != 7 || cfg.KeySalt != "example-salt" || cfg.Alphabet != "abcdefghijklmnopqrstuvwxyz" ||
		cfg.MaxKeyRetries != 9 || cfg.Tracking != (shorturl.TrackingConfig{}) {
		t.Fatalf("unexpected env settings %+v", cfg)
	}

	selected := db.Connection(ctx, "links")
	if count, err := db.Table("migrations").Count(selected); err != nil || count != 2 {
		t.Fatalf("migrations on named database = %d, %v", count, err)
	}
	link := makeLink(t, ctx, "named", "http://example.com", nil)
	if link.DefaultShortURL != "https://short.example/links/named" || link.DestinationURL != "http://example.com" || !link.ForwardQueryParams {
		t.Fatalf("link did not apply env defaults: %+v", link)
	}
	if count, err := db.Table("short_urls").Count(selected); err != nil || count != 1 {
		t.Fatalf("links on named database = %d, %v", count, err)
	}
	client.WithoutRedirects().Get("/links/named").AssertStatus(http.StatusNotFound)
	if _, err := laravelshorturl.From(ctx).Resolve(ctx, link.URLKey, shorturl.VisitInput{}); err != nil {
		t.Fatal(err)
	}
}

func TestRootSlashPrefixAndEnvIsolation(t *testing.T) {
	t.Setenv("SHORT_URL_PREFIX", "")
	options := appOptions(t)
	options.Env = config.NewEnv(map[string]string{
		"APP_ENV":          "testing",
		"APP_URL":          "https://app.example",
		"SHORT_URL_PREFIX": "/",
	})
	options.Config = config.FromEnv(options.Env)
	options.Packages = []laravel.Package{laravelshorturl.New()}
	client := laraveltest.New(t, options)
	client.Command("migrate").AssertSuccessful()
	link := makeLink(t, client.Context(), "root", destination, nil)
	if cfg := laravelshorturl.From(client.Context()).Config(); cfg.NormalizedPrefix() != "" {
		t.Fatalf("root slash normalized prefix = %q", cfg.NormalizedPrefix())
	}
	client.WithoutRedirects().Get("/" + link.URLKey).AssertStatus(http.StatusMovedPermanently)

	visits, err := laravelshorturl.Visits(client.Context(), link.ID)
	if err != nil || len(visits) != 1 {
		t.Fatalf("visits = %d, %v", len(visits), err)
	}
	parent, err := laravelshorturl.ShortURLForVisit(client.Context(), visits[0])
	if err != nil || parent.ID != link.ID || parent.URLKey != link.URLKey {
		t.Fatalf("ShortURLForVisit = %+v, %v", parent, err)
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, test := range []struct {
		name, setting, value string
		domainError          bool
	}{
		{"too short", "SHORT_URL_KEY_LENGTH", "2", true},
		{"invalid integer", "SHORT_URL_KEY_LENGTH", "many", false},
		{"invalid scheme", "SHORT_URL_ALLOWED_URL_SCHEMES", "javascript:", true},
		{"missing connection", "SHORT_URL_CONNECTION", "unknown", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := appOptions(t)
			options.Env = config.NewEnv(map[string]string{test.setting: test.value})
			options.Packages = []laravel.Package{laravelshorturl.New()}
			app, err := laravel.New(options)
			if err == nil {
				_ = app.Close()
				t.Fatal("invalid configuration registered")
			}
			if test.domainError && !errors.Is(err, shorturl.ErrInvalidConfig) {
				t.Fatalf("startup error = %v; want ErrInvalidConfig", err)
			}
		})
	}
}
