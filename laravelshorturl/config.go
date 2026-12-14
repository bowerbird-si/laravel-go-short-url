package laravelshorturl

import (
	"strings"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url"
	"go.laravel.com/config"
	"go.laravel.com/web"
)

// Config extends PHP's config/short-url.php with Laravel for Go dependencies.
// Start with [DefaultConfig] or override settings in a [New] callback.
// Set Prefix to "" in a callback or SHORT_URL_PREFIX=/ in environment
// configuration to serve links at the root.
type Config struct {
	shorturl.Config

	// Connection selects the database connection used by the package.
	Connection string
	// DisableDefaultRoute corresponds to PHP's disable_default_route.
	DisableDefaultRoute bool
	// Middleware corresponds to PHP's middleware on the default route.
	Middleware []web.Middleware
	// KeyGenerator overrides the generator used by PHP's Builder.
	KeyGenerator shorturl.KeyGenerator
	// UserAgentDriver corresponds to PHP's user_agent_driver.
	UserAgentDriver shorturl.UserAgentDriver
	// Store overrides database storage for PHP's ShortURL and ShortURLVisit models.
	Store shorturl.Store
	// Clock supplies the time used by the Builder and Resolver. It defaults to time.Now.
	Clock func() time.Time
}

// DefaultConfig returns the defaults from PHP's config/short-url.php.
func DefaultConfig() Config {
	return Config{Config: shorturl.DefaultConfig(), Clock: time.Now}
}

func (cfg *Config) readFrom(env *config.Env) {
	if value, ok := env.Lookup("SHORT_URL_PREFIX"); ok {
		cfg.Prefix = value
	}
	cfg.Connection = env.String("SHORT_URL_CONNECTION", cfg.Connection)
	cfg.DisableDefaultRoute = env.Bool("SHORT_URL_DISABLE_DEFAULT_ROUTE", cfg.DisableDefaultRoute)
	cfg.DefaultURL = env.String("SHORT_URL_DEFAULT_URL", cfg.DefaultURL)
	cfg.ForwardQueryParams = env.Bool("SHORT_URL_FORWARD_QUERY_PARAMS", cfg.ForwardQueryParams)
	cfg.EnforceHTTPS = env.Bool("SHORT_URL_ENFORCE_HTTPS", cfg.EnforceHTTPS)
	if value, ok := env.Lookup("SHORT_URL_ALLOWED_URL_SCHEMES"); ok {
		cfg.AllowedURLSchemes = strings.Split(value, ",")
		for i, scheme := range cfg.AllowedURLSchemes {
			cfg.AllowedURLSchemes[i] = strings.TrimSpace(scheme)
		}
	}
	cfg.KeyLength = env.Int("SHORT_URL_KEY_LENGTH", cfg.KeyLength)
	cfg.KeySalt = env.String("SHORT_URL_KEY_SALT", cfg.KeySalt)
	cfg.Alphabet = env.String("SHORT_URL_ALPHABET", cfg.Alphabet)
	cfg.MaxKeyRetries = env.Int("SHORT_URL_MAX_KEY_RETRIES", cfg.MaxKeyRetries)
	cfg.Tracking.DefaultEnabled = env.Bool("SHORT_URL_TRACK_VISITS", cfg.Tracking.DefaultEnabled)
	fields := &cfg.Tracking.Fields
	fields.IPAddress = env.Bool("SHORT_URL_TRACK_IP_ADDRESS", fields.IPAddress)
	fields.OperatingSystem = env.Bool("SHORT_URL_TRACK_OPERATING_SYSTEM", fields.OperatingSystem)
	fields.OperatingSystemVersion = env.Bool("SHORT_URL_TRACK_OPERATING_SYSTEM_VERSION", fields.OperatingSystemVersion)
	fields.Browser = env.Bool("SHORT_URL_TRACK_BROWSER", fields.Browser)
	fields.BrowserVersion = env.Bool("SHORT_URL_TRACK_BROWSER_VERSION", fields.BrowserVersion)
	fields.RefererURL = env.Bool("SHORT_URL_TRACK_REFERER_URL", fields.RefererURL)
	fields.DeviceType = env.Bool("SHORT_URL_TRACK_DEVICE_TYPE", fields.DeviceType)
}
