# Migrating from PHP

Map `ashallendesign/short-url` v8.6.0 facades, builder calls, config keys, models, and routes to `laravel-go-short-url`, including every deliberate difference.

## Side-by-side example

PHP (`ashallendesign/short-url`):

```php
use AshAllenDesign\ShortURL\Facades\ShortURL;

$shortURL = ShortURL::destinationUrl('http://example.com/guide')
    ->singleUse()
    ->redirectStatusCode(302)
    ->forwardQueryParams()
    ->trackIPAddress(false)
    ->make();
```

Go (`laravel-go-short-url`):

```go
builder, err := laravelshorturl.NewBuilder(ctx)
if err != nil {
	return err
}
link, err := builder.
	DestinationURL("http://example.com/guide").
	SingleUse(true).
	RedirectStatusCode(http.StatusFound).
	ForwardQueryParams(true).
	TrackIPAddress(false).
	Make(ctx)
```

## API mapping

| PHP (`ashallendesign/short-url`) | Go (`laravel-go-short-url`) |
| --- | --- |
| `ShortURLProvider` | `laravelshorturl.New(...)` in `laravel.Options.Packages` |
| `ShortURL::destinationUrl($url)` | `builder.DestinationURL(url)` |
| `ShortURL::singleUse($bool)` | `builder.SingleUse(bool)` |
| `ShortURL::secure($bool)` | `builder.Secure(bool)` |
| `ShortURL::forwardQueryParams($bool)` | `builder.ForwardQueryParams(bool)` |
| `ShortURL::trackVisits($bool)` | `builder.TrackVisits(bool)` |
| `ShortURL::trackIPAddress($bool)` | `builder.TrackIPAddress(bool)` |
| `ShortURL::trackOperatingSystem($bool)` | `builder.TrackOperatingSystem(bool)` |
| `ShortURL::trackOperatingSystemVersion($bool)` | `builder.TrackOperatingSystemVersion(bool)` |
| `ShortURL::trackBrowser($bool)` | `builder.TrackBrowser(bool)` |
| `ShortURL::trackBrowserVersion($bool)` | `builder.TrackBrowserVersion(bool)` |
| `ShortURL::trackRefererURL($bool)` | `builder.TrackRefererURL(bool)` |
| `ShortURL::trackDeviceType($bool)` | `builder.TrackDeviceType(bool)` |
| `ShortURL::urlKey($key)` | `builder.URLKey(key)` |
| `ShortURL::keyGenerator($gen)` | `builder.KeyGenerator(gen)` |
| `ShortURL::redirectStatusCode($code)` | `builder.RedirectStatusCode(code)` |
| `ShortURL::activateAt($carbon)` | `builder.ActivateAt(time.Time)` |
| `ShortURL::deactivateAt($carbon)` | `builder.DeactivateAt(time.Time)` |
| `ShortURL::generateKeyUsing($seed)` | `builder.GenerateKeyUsing(seed)` |
| `ShortURL::beforeCreate($closure)` | `builder.BeforeCreate(func(*shorturl.ShortURL))` |
| `ShortURL::when($cond, $cb)` / `unless` | `builder.When(cond, cb)` / `builder.Unless(cond, cb)` |
| `ShortURL::toArray()` | `builder.ToRecord()` |
| `ShortURL::make()` | `builder.Make(ctx)` |
| `ShortURL::resetOptions()` | `builder.ResetOptions()` |
| `ShortURL::routes()` | `laravelshorturl.Routes(route, prefix, middleware...)` |
| `ShortURL::findByKey($key)` | `laravelshorturl.FindByKey(ctx, key)` |
| `ShortURL::findByDestinationURL($url)` | `laravelshorturl.FindByDestinationURL(ctx, url)` |
| `$shortURL->visits` | `laravelshorturl.Visits(ctx, shortURL.ID)` |
| `$shortURL->trackingEnabled()` | `shortURL.TrackingEnabled()` |
| `$shortURL->trackingFields()` | `shortURL.TrackingFields()` |
| `$visit->shortURL` | `laravelshorturl.ShortURLForVisit(ctx, visit)` |
| `ShortURLController` | `laravelshorturl.Handler` |
| `ShortURLVisited` event | `laravelshorturl.ShortURLVisited` |
| `UrlKeyGenerator` interface | `shorturl.KeyGenerator` |
| `UserAgentDriver` interface | `shorturl.UserAgentDriver` |

## Deliberate differences

Every `diverged` row in [`parity.toml`](../parity.toml) is listed here:

1. **Random key generation (`key_generator.default`):** Unseeded keys are generated using `crypto/rand` with unbiased rejection sampling and bounded collision retries (`MaxKeyRetries`, default `16`). Deterministic Hashids encoding is still used when you call `GenerateKeyUsing(seed)` with a positive integer seed.
2. **Allowed URL schemes (`config.allowed_url_schemes`):** Only absolute `http://` and `https://` destination URLs with a valid host and no ASCII control characters are accepted. Custom schemes (such as `javascript:`, `data:`, `mailto:`, or `whatsapp://`) are rejected.
3. **Always-on configuration validation (`config.validate_config`):** `NewBuilder`, `NewResolver`, and `laravelshorturl.Package.Register` always validate configuration rather than gating validation behind a `validate_config` boolean.
4. **No Eloquent model factories (`config.factories`):** Construct `shorturl.ShortURL` and `shorturl.ShortURLVisit` structs directly in Go tests instead of configuring factory classes.

Additional Go-specific details to keep in mind:

- **Boolean builder arguments:** Go does not support default parameter values, so methods like `SingleUse(true)`, `Secure(false)`, and `ForwardQueryParams(true)` take an explicit `bool`.
- **Root-level prefix via environment:** Because `go.laravel.com/config.Env` treats blank dotenv values as unset, set `SHORT_URL_PREFIX=/` in `.env` (or `cfg.Prefix = ""` in a Go callback) to serve short links at `/{shortURLKey}`.
- **HTTPS scheme upgrade:** `Secure(true)` / `EnforceHTTPS` rewrites only the leading `http://` scheme to `https://` and leaves any `http://` substrings inside paths or query parameters untouched.
- Go inserts forwarded query parameters before any `#fragment` and preserves repeated incoming keys such as `?x=1&x=2`. PHP's `Request::query()` keeps the last value for each repeated key.
- The pure-Go `DefaultUserAgentDriver` covers major browser, OS, and device patterns plus all eight PHP User-Agent conformance fixtures. Configure a custom `shorturl.UserAgentDriver` if your application needs full `whichbrowser/parser` coverage.
- `ToRecord()` returns a fresh candidate without retaining a generated key on the builder. Use `Make()` to generate and persist a key, with collision retry for random keys.
- `BeforeCreate` accepts a callback that mutates typed `shorturl.ShortURL` fields. Go revalidates the record after the callback. PHP's callback can write arbitrary Eloquent attributes.
- **Full `ResetOptions`:** `Builder.ResetOptions` resets every option, including `TrackOperatingSystemVersion`, callbacks, seeds, and pending validation errors.
- **Atomic single-use redemption:** `ClaimAndRecordVisit` checks availability after locking the link and commits `consumed_at` and the visit together. When migrating an existing PHP database, run `migrate` to apply `2026_12_14_000001_add_consumed_at_and_widen_default_short_url`, which adds `consumed_at`, widens `default_short_url` to `TEXT`, and backfills `consumed_at` from existing `short_url_visits` rows before any visit-retention cleanup runs. Once `consumed_at` is populated (either by that migration or on a claim), deleting visit rows later does not reopen the link.
