# Configuration

Configure `laravel-go-short-url` with environment variables or programmatic callbacks in `laravelshorturl.New`, with every setting validated at startup.

## Environment variables

When `laravelshorturl.New()` registers with Laravel for Go, it reads `SHORT_URL_*` variables from `app.Env()` before running any programmatic callbacks you pass to `New`.

| Variable | Default | Description |
| --- | --- | --- |
| `SHORT_URL_PREFIX` | `/short` | Route prefix for the default redirect route and `default_short_url`. Set to `/` to serve links at the site root (`/{shortURLKey}`). |
| `SHORT_URL_CONNECTION` | `""` | Named database connection from `config.Database.Connections`. Empty uses the default connection. |
| `SHORT_URL_DISABLE_DEFAULT_ROUTE` | `false` | When `true`, skips automatic registration of the default redirect route so you can mount `laravelshorturl.Routes` or `laravelshorturl.Handler` yourself. |
| `SHORT_URL_DEFAULT_URL` | `""` | Base URL used to build `default_short_url`. Empty falls back to `APP_URL`. |
| `SHORT_URL_FORWARD_QUERY_PARAMS` | `false` | Default value for forwarding incoming request query parameters to the destination URL. |
| `SHORT_URL_ENFORCE_HTTPS` | `true` | Upgrades leading `http://` destination URLs to `https://` by default unless overridden with `Builder.Secure(false)`. |
| `SHORT_URL_ALLOWED_URL_SCHEMES` | `http://,https://` | Comma-separated scheme allowlist. Only `http://` and `https://` are accepted; set `https://` to disallow plain HTTP destinations. |
| `SHORT_URL_KEY_LENGTH` | `5` | Generated key length in characters. Must be between `3` and `255`. |
| `SHORT_URL_KEY_SALT` | `AshAllenDesign\ShortURL` | Non-empty salt used by Hashids when `Builder.GenerateKeyUsing(seed)` is called with a positive seed. |
| `SHORT_URL_ALPHABET` | `a-zA-Z1-90` (62 chars) | Allowed characters for generated keys. Must contain at least 16 unique printable ASCII characters and no `/`, `?`, `#`, `%`, `\`, or whitespace. |
| `SHORT_URL_MAX_KEY_RETRIES` | `16` | Maximum random key generation attempts before returning `ErrKeyGenerationFailed`. Zero uses `16`. |
| `SHORT_URL_TRACK_VISITS` | `true` | Default for `ShortURL.TrackVisits`. When `false`, visits record only `short_url_id` and `visited_at`. |
| `SHORT_URL_TRACK_IP_ADDRESS` | `true` | Default for recording visitor IP addresses when visit tracking is enabled. |
| `SHORT_URL_TRACK_OPERATING_SYSTEM` | `true` | Default for recording parsed operating system names. |
| `SHORT_URL_TRACK_OPERATING_SYSTEM_VERSION` | `true` | Default for recording parsed operating system versions. |
| `SHORT_URL_TRACK_BROWSER` | `true` | Default for recording parsed browser names. |
| `SHORT_URL_TRACK_BROWSER_VERSION` | `true` | Default for recording parsed browser versions. |
| `SHORT_URL_TRACK_REFERER_URL` | `true` | Default for recording the `Referer` header. |
| `SHORT_URL_TRACK_DEVICE_TYPE` | `true` | Default for recording device type (`desktop`, `mobile`, `tablet`, or `robot`). |

## Programmatic configuration

Pass one or more callbacks to `laravelshorturl.New` to override environment values or wire Go dependencies such as middleware, a custom key generator, a custom User-Agent driver, or a test clock:

```go
pkg := laravelshorturl.New(func(cfg *laravelshorturl.Config) {
	cfg.Prefix = "/s"
	cfg.DefaultURL = "https://go.example.test"
	cfg.KeyLength = 8
	cfg.Tracking.Fields.IPAddress = false
	cfg.Middleware = []web.Middleware{myRateLimitMiddleware}
})
```

To serve short links from the site root (`https://go.example.test/<key>`), set `cfg.Prefix = ""` in a callback or `SHORT_URL_PREFIX=/` in your environment configuration.

## Confidential links and visit tracking

The PHP-compatible five-character default gives about 30 bits of entropy with the default
62-character alphabet. Use it for public aliases. For confidential or invite links using that alphabet,
set `KeyLength >= 22` for about 131 bits of entropy or more.

Single-use claiming sets `consumed_at` in the same transaction that inserts the visit.
Single-use and expiring redirects and availability `404` responses carry `Cache-Control: no-store`.
Both built-in stores apply the tracking switches before persisting a visit, clearing metadata
for each disabled field or for all fields when `TrackVisits` is disabled.

## Named database connections

When you set `cfg.Connection = "links"` (or `SHORT_URL_CONNECTION=links`), `Register` checks that the connection exists in `app.Config().Database.Connections` and registers migrations targeting that connection. Run migrations against that connection so Laravel records the migration state on the same database:

```shellscript
go run . migrate --database=links
```

## Validation rules

`shorturl.Config.Validate`, `shorturl.NewBuilder`, `shorturl.NewResolver`, and `laravelshorturl.Package.Register` validate configuration eagerly and wrap failures in `shorturl.ErrInvalidConfig`:

- `KeyLength` must be between `3` and `255`. The longest possible key after encoding must fit in `255` bytes.
- `KeySalt` must be non-empty.
- `Alphabet` must contain at least 16 unique printable ASCII characters without whitespace or path/query delimiters (`/?#%\`).
- `AllowedURLSchemes` must be non-empty and contain only `http://` and/or `https://`.
- `MaxKeyRetries` cannot be negative.
- `DefaultURL` and `AppURL`, when non-empty, must be valid `http://` or `https://` URLs with a host. Queries, fragments, and ASCII control characters are rejected.
- `Connection`, when non-empty in `laravelshorturl.Config`, must match a configured entry in `config.Database.Connections`.
