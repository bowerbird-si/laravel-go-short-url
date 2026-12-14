// Provenance: ported from config/short-url.php and Validation in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import (
	"fmt"
	"strings"
)

const (
	defaultAlphabet   = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890"
	defaultKeySalt    = `AshAllenDesign\ShortURL`
	defaultMaxRetries = 16
)

// Config holds the core settings from PHP's config/short-url.php.
// Start with DefaultConfig and override settings such as Prefix.
type Config struct {
	// Prefix is PHP's prefix. An empty string omits the route prefix.
	Prefix string
	// DefaultURL is PHP's default_url, an optional override for AppURL.
	DefaultURL string
	// AppURL is PHP's app.url fallback when DefaultURL is empty.
	AppURL string
	// ForwardQueryParams is PHP's forward_query_params default.
	ForwardQueryParams bool
	// EnforceHTTPS is PHP's enforce_https default.
	EnforceHTTPS bool
	// AllowedURLSchemes is PHP's allowed_url_schemes, restricted to HTTP and HTTPS.
	AllowedURLSchemes []string
	// KeyLength is PHP's key_length.
	KeyLength int
	// KeySalt is PHP's key_salt.
	KeySalt string
	// Alphabet is PHP's alphabet. Duplicate characters are ignored by the generator.
	Alphabet string
	// MaxKeyRetries is the maximum number of attempts for a random key. Zero uses 16.
	MaxKeyRetries int
	// Tracking is PHP's tracking configuration.
	Tracking TrackingConfig
}

// TrackingConfig is PHP's tracking configuration, including its default_enabled and fields settings.
type TrackingConfig struct {
	// DefaultEnabled is PHP's tracking.default_enabled.
	DefaultEnabled bool
	// Fields is PHP's tracking.fields.
	Fields TrackingFieldsConfig
}

// TrackingFieldsConfig holds PHP's tracking.fields switches.
type TrackingFieldsConfig struct {
	// IPAddress is PHP's ip_address switch.
	IPAddress bool
	// OperatingSystem is PHP's operating_system switch.
	OperatingSystem bool
	// OperatingSystemVersion is PHP's operating_system_version switch.
	OperatingSystemVersion bool
	// Browser is PHP's browser switch.
	Browser bool
	// BrowserVersion is PHP's browser_version switch.
	BrowserVersion bool
	// RefererURL is PHP's referer_url switch.
	RefererURL bool
	// DeviceType is PHP's device_type switch.
	DeviceType bool
}

// DefaultConfig returns the defaults from PHP's config/short-url.php, with a 16-attempt random key budget.
func DefaultConfig() Config {
	return Config{
		Prefix:            "/short",
		EnforceHTTPS:      true,
		AllowedURLSchemes: httpSchemes(),
		KeyLength:         5,
		KeySalt:           defaultKeySalt,
		Alphabet:          defaultAlphabet,
		MaxKeyRetries:     defaultMaxRetries,
		Tracking: TrackingConfig{
			DefaultEnabled: true,
			Fields: TrackingFieldsConfig{
				IPAddress:              true,
				OperatingSystem:        true,
				OperatingSystemVersion: true,
				Browser:                true,
				BrowserVersion:         true,
				RefererURL:             true,
				DeviceType:             true,
			},
		},
	}
}

// NormalizedPrefix trims the surrounding slashes as in PHP's Builder::prefix.
func (cfg Config) NormalizedPrefix() string {
	return strings.Trim(cfg.Prefix, "/")
}

// Validate checks the settings, corresponding to PHP's Validation::validateConfig.
// Use errors.Is(err, ErrInvalidConfig) to detect invalid settings.
func (cfg Config) Validate() error {
	switch {
	case cfg.KeyLength < 3 || cfg.KeyLength > maxURLKeyLength:
		return fmt.Errorf("%w: key length must be between 3 and %d", ErrInvalidConfig, maxURLKeyLength)
	case cfg.KeySalt == "":
		return fmt.Errorf("%w: key salt is empty", ErrInvalidConfig)
	case !validAlphabet(cfg.Alphabet):
		return fmt.Errorf("%w: alphabet must have at least 16 unique printable ASCII characters without path delimiters", ErrInvalidConfig)
	case cfg.KeyLength*maxAlphabetEncodedByteLength(cfg.Alphabet) > maxURLKeyLength:
		return fmt.Errorf("%w: encoded key length can exceed %d bytes", ErrInvalidConfig, maxURLKeyLength)
	case !validSchemes(cfg.AllowedURLSchemes):
		return fmt.Errorf("%w: allowed schemes must contain only http:// or https://", ErrInvalidConfig)
	case cfg.MaxKeyRetries < 0:
		return fmt.Errorf("%w: maximum key retries cannot be negative", ErrInvalidConfig)
	}
	if cfg.DefaultURL != "" {
		if err := validateBaseURL(cfg.DefaultURL); err != nil {
			return fmt.Errorf("%w: default URL: %w", ErrInvalidConfig, err)
		}
	}
	if cfg.AppURL != "" {
		if err := validateBaseURL(cfg.AppURL); err != nil {
			return fmt.Errorf("%w: app URL: %w", ErrInvalidConfig, err)
		}
	}
	return nil
}

func validateBaseURL(raw string) error {
	if strings.ContainsAny(raw, "?#") {
		return fmt.Errorf("%w: base URL must omit query and fragment", ErrInvalidDestinationURL)
	}
	return ValidateDestinationURL(raw, httpSchemes())
}

func maxAlphabetEncodedByteLength(alphabet string) int {
	for i := range len(alphabet) {
		if !isURLKeyLiteral(alphabet[i]) {
			return 3
		}
	}
	return 1
}

func validAlphabet(alphabet string) bool {
	var seen [128]bool
	count := 0
	for i := range len(alphabet) {
		c := alphabet[i]
		if c < '!' || c > '~' || strings.ContainsRune(`/?#%\`, rune(c)) {
			return false
		}
		if !seen[c] {
			seen[c] = true
			count++
		}
	}
	return count >= 16
}

func validSchemes(schemes []string) bool {
	if len(schemes) == 0 {
		return false
	}
	for _, scheme := range schemes {
		if !strings.EqualFold(scheme, "http://") && !strings.EqualFold(scheme, "https://") {
			return false
		}
	}
	return true
}

func httpSchemes() []string {
	return []string{"http://", "https://"}
}
