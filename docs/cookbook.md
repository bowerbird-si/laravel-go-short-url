# Cookbook

Task-oriented, end-to-end recipes for creating single-use and expiring links, forwarding query parameters, disabling IP storage, handling `ShortURLVisited` events, and mounting custom redirect routes.

Every Go recipe below is compiled and verified in [`laravelshorturl/cookbook_test.go`](../laravelshorturl/cookbook_test.go).

## Single-use invite link with an expiration window

**Goal:** Issue a one-time link that activates at a scheduled time, expires after 24 hours, redirects with `302 Found`, and sends `Cache-Control: no-store`.

Register the package with 22-character random keys in `laravel.Options.Packages`, then run `migrate`.

```go
pkg := laravelshorturl.New(func(cfg *laravelshorturl.Config) {
	cfg.KeyLength = 22
})
```

With the default 62-character alphabet, 22 random characters provide about 131 bits of entropy for
confidential invites. The PHP-compatible five-character default provides about 30 bits and is suitable
for public aliases.

```go
func createInviteLink(ctx context.Context, now time.Time) (*shorturl.ShortURL, error) {
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		return nil, err
	}
	return builder.
		DestinationURL("https://example.com/invites/onboarding").
		SingleUse(true).
		RedirectStatusCode(http.StatusFound).
		ActivateAt(now.Add(5 * time.Minute)).
		DeactivateAt(now.Add(24 * time.Hour)).
		Make(ctx)
}
```

Before `ActivatedAt`, after `DeactivatedAt`, and after redemption, the handler returns `404 Not Found`.
The store checks the time after locking the link and writes `consumed_at` and the visit in one
transaction. The redirect and availability errors both include `Cache-Control: no-store`.

## Forwarding query parameters safely

**Goal:** Preserve UTM or campaign query parameters from the incoming short link and append them to a destination URL that already has query parameters and a `#fragment`.

```go
func createCampaignLink(ctx context.Context) (*shorturl.ShortURL, error) {
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		return nil, err
	}
	return builder.
		DestinationURL("https://example.com/launch?ref=newsletter#pricing").
		URLKey("launch-2026").
		ForwardQueryParams(true).
		Make(ctx)
}
```

**How it works and pitfalls:** A request to `/short/launch-2026?utm_source=digest&utm_medium=email` redirects to `https://example.com/launch?ref=newsletter&utm_source=digest&utm_medium=email#pricing`. Incoming parameters are decoded and re-encoded in order, inserted before `#pricing`, and bounded by `shorturl.MaxURLLength` (`8192` bytes).

## Privacy-focused visit tracking without IP addresses

**Goal:** Record browser, OS, device type, and referrer analytics while ensuring visitor IP addresses are never stored (`NULL` in SQL).

```go
pkg := laravelshorturl.New(func(cfg *laravelshorturl.Config) {
	cfg.Tracking.Fields.IPAddress = false
})
```

You can also disable IP tracking per link with `builder.TrackIPAddress(false)`, or turn off all visitor metadata with `builder.TrackVisits(false)`:

```go
func createNoIPLink(ctx context.Context) (*shorturl.ShortURL, error) {
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		return nil, err
	}
	return builder.
		DestinationURL("https://example.com/privacy-first").
		TrackVisits(true).
		TrackIPAddress(false).
		Make(ctx)
}
```

**How it works and pitfalls:** When `TrackVisits` is `false`, a minimal visit row (`short_url_id` and `visited_at` only, with all metadata columns `NULL`) is still inserted to preserve visit counts without storing visitor metadata. The store clears disabled fields before writing the visit.

## Listening to `ShortURLVisited` events

**Goal:** Run application logic after each successful redirect commits to the database.

```go
listener := laravel.Listen(func(ctx context.Context, visited laravelshorturl.ShortURLVisited) error {
	slog.InfoContext(ctx, "short link visited",
		"short_url_id", visited.ShortURL.ID,
		"visit_id", visited.Visit.ID,
	)
	return nil
})
```

Register `listener` in `laravel.Options.Listeners`.

**How it works and pitfalls:** `laravelshorturl` dispatches `ShortURLVisited` via `db.AfterCommit`, so listeners run only after the visit row is committed. If a visit is rejected (`404 Not Found` because the key is missing, expired, inactive, or single-use exhausted), no event is dispatched.

## Custom redirect route with application middleware

**Goal:** Disable the default `/short/{shortURLKey}` route and mount the redirect handler under a custom prefix and middleware stack.

```go
opts := laravel.Options{
	Packages: []laravel.Package{
		laravelshorturl.New(func(cfg *laravelshorturl.Config) {
			cfg.DisableDefaultRoute = true
			cfg.Prefix = "/go"
		}),
	},
	Routes: laravel.Routes{
		Bare: func(route *routing.Router, _ *config.Config) {
			laravelshorturl.Routes(route, "/go", customHeaderMiddleware)
		},
	},
}
```

**How it works and pitfalls:** Keep `cfg.Prefix` aligned with the prefix passed to `laravelshorturl.Routes` so `ShortURL.DefaultShortURL` matches the mounted route path.

## Deterministic keys for migrations or imports

**Goal:** Generate deterministic Hashids keys for explicit positive integer IDs while keeping `crypto/rand` for normal unseeded links.

```go
func createSeededLink(ctx context.Context, legacyID int64) (*shorturl.ShortURL, error) {
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		return nil, err
	}
	return builder.
		DestinationURL("https://example.com/archive").
		GenerateKeyUsing(legacyID).
		Make(ctx)
}
```

**How it works and pitfalls:** With the default salt and alphabet, `GenerateKeyUsing(123)` produces `4ZRw4`, matching PHP's `Builder::generateKeyUsing(123)`. Unlike random keys, explicit seeds and explicit `URLKey` values do not retry on collision and return `shorturl.ErrKeyExists` if the key is already taken.
