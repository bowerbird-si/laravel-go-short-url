package laravelshorturl

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/routing"
)

// Package corresponds to PHP's ShortURL service provider. Each application
// gets its own [Service] when it registers the package.
type Package struct {
	configure []func(*Config)
}

var _ laravel.Package = (*Package)(nil)

// New constructs the Go equivalent of PHP's ShortURL service provider.
// Add it to laravel.Options.Packages and customize settings in the callbacks.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register installs migrations, services, and routes, as PHP's service provider does.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := DefaultConfig()
	cfg.readFrom(app.Env())
	if err := app.Env().Err(); err != nil {
		return fmt.Errorf("laravelshorturl: %w", err)
	}
	for _, configure := range p.configure {
		if configure != nil {
			configure(&cfg)
		}
	}
	if cfg.AppURL == "" {
		cfg.AppURL = app.Config().App.URL
	}
	if cfg.Connection != "" {
		if _, ok := app.Config().Database.Connections[cfg.Connection]; !ok {
			return fmt.Errorf("laravelshorturl: %w: unknown database connection %q", shorturl.ErrInvalidConfig, cfg.Connection)
		}
	}
	svc, err := newService(cfg)
	if err != nil {
		return fmt.Errorf("laravelshorturl: %w", err)
	}
	app.Migrations(Migrations(cfg.Connection)...)
	app.Services(svc)
	if !cfg.DisableDefaultRoute {
		app.Bare(func(route *routing.Router, _ *config.Config) {
			Routes(route, svc.cfg.Prefix, svc.cfg.Middleware...)
		})
	}
	return nil
}

// Service provides the application-scoped equivalents of PHP's Builder,
// Resolver, and model queries. Retrieve it with [From].
type Service struct {
	cfg      Config
	resolver *shorturl.Resolver
}

func newService(cfg Config) (*Service, error) {
	cfg.AllowedURLSchemes = slices.Clone(cfg.AllowedURLSchemes)
	cfg.Middleware = slices.Clone(cfg.Middleware)
	if cfg.Store == nil {
		cfg.Store = &DBStore{Connection: cfg.Connection}
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	opts := []shorturl.ResolverOption{shorturl.WithResolverClock(cfg.Clock), shorturl.WithVisitedHook(dispatchVisit)}
	if cfg.UserAgentDriver != nil {
		opts = append(opts, shorturl.WithUserAgentDriver(cfg.UserAgentDriver))
	}
	resolver, err := shorturl.NewResolver(cfg.Store, cfg.Config, opts...)
	if err != nil {
		return nil, err
	}
	svc := &Service{cfg: cfg, resolver: resolver}
	if _, err := svc.Builder(); err != nil {
		return nil, err
	}
	return svc, nil
}

func dispatchVisit(ctx context.Context, record *shorturl.ShortURL, visit *shorturl.ShortURLVisit) error {
	return db.AfterCommit(ctx, func(ctx context.Context) error {
		return event.Dispatch(ctx, ShortURLVisited{ShortURL: *record, Visit: *visit})
	})
}

// Config returns the application's settings, corresponding to PHP's config('short-url').
func (s *Service) Config() Config {
	cfg := s.cfg
	cfg.AllowedURLSchemes = slices.Clone(cfg.AllowedURLSchemes)
	cfg.Middleware = slices.Clone(cfg.Middleware)
	return cfg
}

// Store returns the repository for PHP's ShortURL and ShortURLVisit models.
func (s *Service) Store() shorturl.Store {
	return s.cfg.Store
}

// Builder constructs a fresh builder, like PHP's ShortURL facade.
func (s *Service) Builder() (*shorturl.Builder, error) {
	opts := []shorturl.BuilderOption{shorturl.WithClock(s.cfg.Clock)}
	if s.cfg.KeyGenerator != nil {
		opts = append(opts, shorturl.WithKeyGenerator(s.cfg.KeyGenerator))
	}
	return shorturl.NewBuilder(s.Store(), s.cfg.Config, opts...)
}

// Resolve records a visit and returns a redirect, as PHP's Resolver::handleVisit does.
func (s *Service) Resolve(ctx context.Context, key string, input shorturl.VisitInput) (*shorturl.Resolution, error) {
	return s.resolver.Resolve(ctx, key, input)
}

// FindByID returns the record for a primary key, supporting PHP's ShortURLVisit::shortURL relationship.
func (s *Service) FindByID(ctx context.Context, id int64) (*shorturl.ShortURL, error) {
	return s.Store().FindByID(ctx, id)
}

// ShortURLForVisit returns the parent link for a visit, like PHP's ShortURLVisit::shortURL.
func (s *Service) ShortURLForVisit(ctx context.Context, visit shorturl.ShortURLVisit) (*shorturl.ShortURL, error) {
	return s.Store().FindByID(ctx, visit.ShortURLID)
}

// FindByKey returns the record for an encoded key, like PHP's ShortURL::findByKey.
func (s *Service) FindByKey(ctx context.Context, key string) (*shorturl.ShortURL, error) {
	return s.Store().FindByKey(ctx, key)
}

// FindByDestinationURL returns all links to a destination, like PHP's ShortURL::findByDestinationURL.
func (s *Service) FindByDestinationURL(ctx context.Context, destinationURL string) ([]shorturl.ShortURL, error) {
	return s.Store().FindByDestinationURL(ctx, destinationURL)
}

// Visits lists the visits in PHP's ShortURL::visits relationship.
func (s *Service) Visits(ctx context.Context, shortURLID int64) ([]shorturl.ShortURLVisit, error) {
	return s.Store().Visits(ctx, shortURLID)
}

// From retrieves the contextual service, equivalent to resolving PHP's service
// from the application container. It panics if the package is missing.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// NewBuilder obtains a builder from the configured application, like PHP's ShortURL facade.
func NewBuilder(ctx context.Context) (*shorturl.Builder, error) {
	return From(ctx).Builder()
}

// FindByKey calls PHP's ShortURL::findByKey equivalent using the contextual service.
func FindByKey(ctx context.Context, key string) (*shorturl.ShortURL, error) {
	return From(ctx).FindByKey(ctx, key)
}

// FindByDestinationURL calls PHP's ShortURL::findByDestinationURL equivalent.
func FindByDestinationURL(ctx context.Context, destinationURL string) ([]shorturl.ShortURL, error) {
	return From(ctx).FindByDestinationURL(ctx, destinationURL)
}

// ShortURLForVisit returns the parent link for a visit, like PHP's ShortURLVisit::shortURL.
func ShortURLForVisit(ctx context.Context, visit shorturl.ShortURLVisit) (*shorturl.ShortURL, error) {
	return From(ctx).ShortURLForVisit(ctx, visit)
}

// Visits returns the rows in PHP's ShortURL::visits relationship using the contextual service.
func Visits(ctx context.Context, shortURLID int64) ([]shorturl.ShortURLVisit, error) {
	return From(ctx).Visits(ctx, shortURLID)
}
