// Provenance: ported from Builder in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Builder configures and stores short URLs, as in PHP's Builder.
// Create one with NewBuilder and use one caller at a time.
type Builder struct {
	store            Store
	cfg              Config
	clock            func() time.Time
	defaultGenerator KeyGenerator

	record     ShortURL
	secure     bool
	seed       int64
	generator  KeyGenerator
	before     func(*ShortURL)
	firstError error
}

// BuilderOption configures NewBuilder.
type BuilderOption func(*Builder)

// WithClock supplies the clock PHP's Builder uses for activation and expiration defaults.
func WithClock(clock func() time.Time) BuilderOption {
	return func(b *Builder) { b.clock = clock }
}

// WithKeyGenerator sets the default generator for this builder, corresponding to PHP's url_key_generator option.
func WithKeyGenerator(generator KeyGenerator) BuilderOption {
	return func(b *Builder) { b.defaultGenerator = generator }
}

// NewBuilder constructs PHP's Builder counterpart with a Store.
// For example, use NewBuilder(NewMemoryStore(), DefaultConfig()).
func NewBuilder(store Store, cfg Config, opts ...BuilderOption) (*Builder, error) {
	if isNil(store) {
		return nil, ErrNilStore
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.AllowedURLSchemes = slices.Clone(cfg.AllowedURLSchemes)
	if cfg.MaxKeyRetries == 0 {
		cfg.MaxKeyRetries = defaultMaxRetries
	}
	b := &Builder{store: store, cfg: cfg, clock: time.Now}
	for _, opt := range opts {
		opt(b)
	}
	if b.clock == nil {
		return nil, ErrInvalidConfig
	}
	if isNil(b.defaultGenerator) {
		generator, err := NewCryptoKeyGenerator(cfg)
		if err != nil {
			return nil, err
		}
		b.defaultGenerator = generator
	}
	return b.ResetOptions(), nil
}

// DestinationURL sets the destination as in PHP's Builder::destinationUrl.
func (b *Builder) DestinationURL(destination string) *Builder {
	b.record.DestinationURL = destination
	return b.remember(ValidateDestinationURL(destination, b.cfg.AllowedURLSchemes))
}

// SingleUse sets whether a link can be redeemed only once, as in PHP's Builder::singleUse.
func (b *Builder) SingleUse(enabled bool) *Builder {
	b.record.SingleUse = enabled
	return b
}

// Secure sets whether to upgrade the destination to HTTPS, as in PHP's Builder::secure.
func (b *Builder) Secure(enabled bool) *Builder {
	b.secure = enabled
	return b
}

// ForwardQueryParams sets request query forwarding, as in PHP's Builder::forwardQueryParams.
func (b *Builder) ForwardQueryParams(enabled bool) *Builder {
	b.record.ForwardQueryParams = enabled
	return b
}

// TrackVisits enables visitor metadata collection, as in PHP's Builder::trackVisits.
func (b *Builder) TrackVisits(enabled bool) *Builder {
	b.record.TrackVisits = enabled
	return b
}

// TrackIPAddress sets IP address collection, as in PHP's Builder::trackIPAddress.
func (b *Builder) TrackIPAddress(enabled bool) *Builder {
	b.record.TrackIPAddress = enabled
	return b
}

// TrackOperatingSystem sets operating-system collection, as in PHP's Builder::trackOperatingSystem.
func (b *Builder) TrackOperatingSystem(enabled bool) *Builder {
	b.record.TrackOperatingSystem = enabled
	return b
}

// TrackOperatingSystemVersion sets OS version collection, as in PHP's Builder::trackOperatingSystemVersion.
func (b *Builder) TrackOperatingSystemVersion(enabled bool) *Builder {
	b.record.TrackOperatingSystemVersion = enabled
	return b
}

// TrackBrowser sets browser name collection, as in PHP's Builder::trackBrowser.
func (b *Builder) TrackBrowser(enabled bool) *Builder {
	b.record.TrackBrowser = enabled
	return b
}

// TrackBrowserVersion sets browser version collection, as in PHP's Builder::trackBrowserVersion.
func (b *Builder) TrackBrowserVersion(enabled bool) *Builder {
	b.record.TrackBrowserVersion = enabled
	return b
}

// TrackRefererURL sets referrer collection, as in PHP's Builder::trackRefererURL.
func (b *Builder) TrackRefererURL(enabled bool) *Builder {
	b.record.TrackRefererURL = enabled
	return b
}

// TrackDeviceType sets device type collection, as in PHP's Builder::trackDeviceType.
func (b *Builder) TrackDeviceType(enabled bool) *Builder {
	b.record.TrackDeviceType = enabled
	return b
}

// URLKey sets an explicit, unencoded URL key, as in PHP's Builder::urlKey.
func (b *Builder) URLKey(key string) *Builder {
	encoded, err := EncodeURLKey(key)
	b.record.URLKey = encoded
	return b.remember(err)
}

// KeyGenerator overrides the generator for the next link, as in PHP's Builder::keyGenerator.
func (b *Builder) KeyGenerator(generator KeyGenerator) *Builder {
	if isNil(generator) {
		return b.remember(ErrKeyGenerationFailed)
	}
	b.generator = generator
	return b
}

// RedirectStatusCode sets a 300–399 redirect status, as in PHP's Builder::redirectStatusCode.
func (b *Builder) RedirectStatusCode(status int) *Builder {
	b.record.RedirectStatusCode = status
	return b.remember(validateRedirectStatus(status))
}

// ActivateAt sets a link's first valid instant, as in PHP's Builder::activateAt.
func (b *Builder) ActivateAt(at time.Time) *Builder {
	if at.IsZero() || at.Before(b.clock()) {
		return b.remember(ErrInvalidActivationTime)
	}
	b.record.ActivatedAt = at
	return b.remember(validateWindow(b.record))
}

// DeactivateAt sets a link's last valid instant, as in PHP's Builder::deactivateAt.
func (b *Builder) DeactivateAt(at time.Time) *Builder {
	if at.IsZero() || at.Before(b.clock()) {
		return b.remember(ErrInvalidDeactivationTime)
	}
	b.record.DeactivatedAt = &at
	return b.remember(validateWindow(b.record))
}

// GenerateKeyUsing sets a deterministic positive seed, as in PHP's Builder::generateKeyUsing.
// A zero seed selects random key generation.
func (b *Builder) GenerateKeyUsing(seed int64) *Builder {
	if seed < 0 {
		return b.remember(ErrInvalidSeed)
	}
	b.seed = seed
	return b
}

// BeforeCreate installs a mutation callback, as in PHP's Builder::beforeCreate.
// It receives a fresh record on each insert attempt. Use EncodeURLKey when changing its URLKey.
func (b *Builder) BeforeCreate(callback func(*ShortURL)) *Builder {
	b.before = callback
	return b
}

// When invokes the callback if condition is true, as in PHP's Builder::when.
func (b *Builder) When(condition bool, callback func(*Builder)) *Builder {
	if condition && callback != nil {
		callback(b)
	}
	return b
}

// Unless invokes the callback if condition is false, as in PHP's Builder::unless.
func (b *Builder) Unless(condition bool, callback func(*Builder)) *Builder {
	return b.When(!condition, callback)
}

// ResetOptions restores the builder defaults, as in PHP's Builder::resetOptions.
func (b *Builder) ResetOptions() *Builder {
	fields := b.cfg.Tracking.Fields
	b.record = ShortURL{
		ForwardQueryParams:          b.cfg.ForwardQueryParams,
		TrackVisits:                 b.cfg.Tracking.DefaultEnabled,
		RedirectStatusCode:          301,
		TrackIPAddress:              fields.IPAddress,
		TrackOperatingSystem:        fields.OperatingSystem,
		TrackOperatingSystemVersion: fields.OperatingSystemVersion,
		TrackBrowser:                fields.Browser,
		TrackBrowserVersion:         fields.BrowserVersion,
		TrackRefererURL:             fields.RefererURL,
		TrackDeviceType:             fields.DeviceType,
	}
	b.generator = b.defaultGenerator
	b.secure = b.cfg.EnforceHTTPS
	b.seed = 0
	b.before = nil
	b.firstError = nil
	return b
}

// ToRecord prepares a fresh candidate without inserting it, as in PHP's Builder::toArray.
// It does not reserve the key or run the BeforeCreate callback.
func (b *Builder) ToRecord() (*ShortURL, error) {
	record, err := b.prepareRecord()
	if err != nil {
		return nil, err
	}
	return b.withKey(record)
}

// Make saves the configured link, as in PHP's Builder::make, and resets the builder after success.
// For example, call builder.DestinationURL("https://example.com").Make(ctx).
func (b *Builder) Make(ctx context.Context) (*ShortURL, error) {
	record, err := b.prepareRecord()
	if err != nil {
		return nil, err
	}
	random := record.URLKey == "" && b.seed == 0
	attempts := 1
	if random {
		attempts = b.cfg.MaxKeyRetries
	}
	for range attempts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		candidate, err := b.withKey(record)
		if err != nil {
			return nil, err
		}
		err = b.create(ctx, candidate)
		if err == nil {
			b.ResetOptions()
			return candidate, nil
		}
		if !random || !errors.Is(err, ErrKeyExists) {
			return nil, err
		}
	}
	return nil, errors.Join(ErrKeyGenerationFailed, ErrKeyExists)
}

func (b *Builder) remember(err error) *Builder {
	if b.firstError == nil {
		b.firstError = err
	}
	return b
}

func (b *Builder) prepareRecord() (ShortURL, error) {
	if b.firstError != nil {
		return ShortURL{}, b.firstError
	}
	record := cloneURL(b.record)
	if err := b.validateDestination(&record); err != nil {
		return ShortURL{}, err
	}
	if record.ActivatedAt.IsZero() {
		record.ActivatedAt = b.clock()
	}
	return record, validateWindow(record)
}

func (b *Builder) withKey(record ShortURL) (*ShortURL, error) {
	record = cloneURL(record)
	if record.URLKey == "" {
		var key string
		var err error
		if b.seed > 0 {
			key, err = b.generator.GenerateKeyUsing(b.seed)
		} else {
			key, err = b.generator.GenerateRandom()
		}
		if err != nil {
			return nil, errors.Join(ErrKeyGenerationFailed, err)
		}
		record.URLKey, err = EncodeURLKey(key)
		if err != nil {
			return nil, errors.Join(ErrKeyGenerationFailed, err)
		}
	}
	record.DefaultShortURL = b.defaultShortURL(record.URLKey)
	return &record, nil
}

func (b *Builder) defaultShortURL(key string) string {
	baseURL := b.cfg.DefaultURL
	if baseURL == "" {
		baseURL = b.cfg.AppURL
	}
	return BuildDefaultShortURL(baseURL, b.cfg.NormalizedPrefix(), key)
}

func (b *Builder) create(ctx context.Context, record *ShortURL) error {
	exists, err := b.store.KeyExists(ctx, record.URLKey)
	if err != nil {
		return err
	}
	if exists {
		return ErrKeyExists
	}
	if b.before != nil {
		initialKey, initialURL := record.URLKey, record.DefaultShortURL
		b.before(record)
		if err := b.validateDestination(record); err != nil {
			return err
		}
		if err := validateRedirectStatus(record.RedirectStatusCode); err != nil {
			return err
		}
		if err := validateEncodedKey(record.URLKey); err != nil {
			return err
		}
		if err := validateWindow(*record); err != nil {
			return err
		}
		if record.URLKey != initialKey && record.DefaultShortURL == initialURL {
			record.DefaultShortURL = b.defaultShortURL(record.URLKey)
		}
	}
	return b.store.Create(ctx, record)
}

func (b *Builder) validateDestination(record *ShortURL) error {
	if err := ValidateDestinationURL(record.DestinationURL, b.cfg.AllowedURLSchemes); err != nil {
		return err
	}
	if b.secure {
		record.DestinationURL = UpgradeToHTTPS(record.DestinationURL)
		return ValidateDestinationURL(record.DestinationURL, b.cfg.AllowedURLSchemes)
	}
	return nil
}

func validateRedirectStatus(status int) error {
	if status < 300 || status > 399 {
		return ErrInvalidRedirectStatusCode
	}
	return nil
}

func validateWindow(record ShortURL) error {
	if record.DeactivatedAt != nil && record.DeactivatedAt.Before(record.ActivatedAt) {
		return ErrInvalidDeactivationTime
	}
	return nil
}
