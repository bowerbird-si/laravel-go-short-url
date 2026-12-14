// Provenance: ported from Resolver, ShortURLController, and ShortURLVisited in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// VisitInput contains the request values PHP's Resolver::handleVisit reads.
type VisitInput struct {
	// IPAddress is the visitor address returned by the application's request adapter.
	IPAddress string
	// UserAgent is the User-Agent header value.
	UserAgent string
	// RefererURL is the Referer header value.
	RefererURL string
	// RawQuery is the incoming encoded query string, without the leading question mark.
	RawQuery string
}

// Resolution contains the redirect and visit produced by PHP's ShortURLController and Resolver.
type Resolution struct {
	// ShortURL is the redeemed PHP ShortURL record.
	ShortURL *ShortURL
	// Visit is the stored PHP ShortURLVisit record.
	Visit *ShortURLVisit
	// RedirectURL is the validated Location target, including any forwarded query.
	RedirectURL string
	// StatusCode is the configured redirect status.
	StatusCode int
}

// VisitedHook is the Go counterpart of PHP's ShortURLVisited event. It runs after the visit is committed.
type VisitedHook func(ctx context.Context, shortURL *ShortURL, visit *ShortURLVisit) error

// Resolver processes visits, corresponding to PHP's Resolver and ShortURLController.
type Resolver struct {
	store  Store
	cfg    Config
	clock  func() time.Time
	driver UserAgentDriver
	hook   VisitedHook
}

// ResolverOption configures NewResolver.
type ResolverOption func(*Resolver)

// WithResolverClock sets the clock used by PHP's Resolver for the visit and time-window checks.
func WithResolverClock(clock func() time.Time) ResolverOption {
	return func(r *Resolver) { r.clock = clock }
}

// WithUserAgentDriver selects the driver, corresponding to PHP's user_agent_driver.
func WithUserAgentDriver(driver UserAgentDriver) ResolverOption {
	return func(r *Resolver) { r.driver = driver }
}

// WithVisitedHook registers a Go handler for PHP's ShortURLVisited event.
func WithVisitedHook(hook VisitedHook) ResolverOption {
	return func(r *Resolver) { r.hook = hook }
}

// NewResolver constructs an equivalent of PHP's Resolver.
// Use the same Store as the Builder that generates links.
func NewResolver(store Store, cfg Config, opts ...ResolverOption) (*Resolver, error) {
	if isNil(store) {
		return nil, ErrNilStore
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.AllowedURLSchemes = slices.Clone(cfg.AllowedURLSchemes)
	r := &Resolver{store: store, cfg: cfg, clock: time.Now, driver: DefaultUserAgentDriver{}}
	for _, opt := range opts {
		opt(r)
	}
	if r.clock == nil || isNil(r.driver) {
		return nil, ErrInvalidConfig
	}
	return r, nil
}

// Resolve redeems a key and records a visit, as in PHP's Resolver::handleVisit.
// If the post-commit hook fails, Resolve returns both the committed resolution and the hook error.
func (r *Resolver) Resolve(ctx context.Context, key string, input VisitInput) (*Resolution, error) {
	var redirect string
	var status int
	record, visit, err := r.store.ClaimAndRecordVisit(ctx, key, r.clock, func(record *ShortURL, now time.Time) (*ShortURLVisit, error) {
		if err := ValidateDestinationURL(record.DestinationURL, r.cfg.AllowedURLSchemes); err != nil {
			return nil, err
		}
		if err := validateRedirectStatus(record.RedirectStatusCode); err != nil {
			return nil, err
		}
		redirect, status = record.DestinationURL, record.RedirectStatusCode
		if record.ForwardQueryParams {
			target, err := ForwardQueryParams(redirect, input.RawQuery)
			if err != nil {
				return nil, err
			}
			redirect = target
		}
		return r.buildVisit(record, now, input), nil
	})
	if err != nil {
		return nil, err
	}

	result := &Resolution{ShortURL: record, Visit: visit, RedirectURL: redirect, StatusCode: status}
	if r.hook != nil {
		eventURL, eventVisit := cloneURL(*record), cloneVisit(*visit)
		return result, r.hook(ctx, &eventURL, &eventVisit)
	}
	return result, nil
}

func (r *Resolver) buildVisit(record *ShortURL, now time.Time, input VisitInput) *ShortURLVisit {
	visit := &ShortURLVisit{ShortURLID: record.ID, VisitedAt: now}
	if !record.TrackingEnabled() {
		return visit
	}

	var info UserAgentInfo
	if record.TrackOperatingSystem || record.TrackOperatingSystemVersion ||
		record.TrackBrowser || record.TrackBrowserVersion || record.TrackDeviceType {
		info = r.driver.Parse(input.UserAgent[:min(len(input.UserAgent), maxUserAgentLength)])
	}
	if info.IsRobot() {
		info.OperatingSystem, info.OperatingSystemVersion = "", ""
	}
	for _, field := range []struct {
		enabled bool
		value   string
		max     int
		target  **string
	}{
		{record.TrackIPAddress, input.IPAddress[:min(len(input.IPAddress), 128)], 45, &visit.IPAddress},
		{record.TrackOperatingSystem, info.OperatingSystem, 255, &visit.OperatingSystem},
		{record.TrackOperatingSystemVersion, info.OperatingSystemVersion, 255, &visit.OperatingSystemVersion},
		{record.TrackBrowser, info.Browser, 255, &visit.Browser},
		{record.TrackBrowserVersion, info.BrowserVersion, 255, &visit.BrowserVersion},
		{record.TrackRefererURL, input.RefererURL[:min(len(input.RefererURL), 4096)], 255, &visit.RefererURL},
		{record.TrackDeviceType, info.DeviceType, 255, &visit.DeviceType},
	} {
		if field.enabled {
			*field.target = sanitizeMetadata(field.value, field.max)
		}
	}
	return visit
}

func sanitizeMetadata(value string, limit int) *string {
	var clean strings.Builder
	for len(value) > 0 {
		char, size := utf8.DecodeRuneInString(value)
		value = value[size:]
		if (char == utf8.RuneError && size == 1) || unicode.IsControl(char) {
			continue
		}
		if clean.Len()+size > limit {
			break
		}
		clean.WriteRune(char)
	}
	if clean.Len() == 0 {
		return nil
	}
	result := clean.String()
	return &result
}
