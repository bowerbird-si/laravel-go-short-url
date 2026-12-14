# Threat model

`laravel-go-short-url` creates shortened URLs stored in a database, serves HTTP redirect routes, enforces single-use and time-windowed link availability, forwards query parameters when opted in, and records visitor metadata when enabled.

## Trust boundaries

| Trusted | Untrusted |
| --- | --- |
| Application configuration (`shorturl.Config`, `laravelshorturl.Config`, prefix, base URL, scheme allowlist, tracking flags, middleware) | Destination URLs supplied by callers or end users when creating short URLs |
| Application database connection and migrations (`go.laravel.com/db`, `go.laravel.com/schema`) | Stored `destination_url` values read back at redirect time (re-validated before emitting a `Location` header as defense in depth) |
| Go `crypto/rand` CSPRNG for random key generation | Incoming HTTP requests to the redirect route: path parameter `shortURLKey`, query string, `User-Agent`, `Referer`, and proxy headers |

Adversaries:

- A caller or attacker attempting to shorten `javascript:`, `data:`, `vbscript:`, `file:`, scheme-relative (`//`), backslash-authority, or CRLF-containing URLs to trigger XSS, open-redirect header injection, or scheme confusion.
- An external visitor guessing or enumerating short URL keys to discover private or single-use links.
- Concurrent visitors racing to redeem a `single_use` link more than once.
- A visitor sending crafted query strings, oversized or malformed `User-Agent` strings, or oversized `Referer` headers to cause HTTP header injection, parser panics, excessive CPU/memory use, or database column overflow.
- A privacy breach from persisting visitor IP addresses when tracking or IP tracking is disabled.

## Assets

- Redirect target safety: every stored and emitted redirect `Location` target must be a valid `http` or `https` URL with a non-empty host and no ASCII control characters or CRLF sequences.
- Key unpredictability: generated random keys must come from `crypto/rand` using unbiased rejection sampling over the configured alphabet, never sequential IDs.
- Single-use integrity: a `single_use` link must grant access to at most one visitor, even under concurrent requests and even when visit tracking is disabled.
- Visitor privacy: IP addresses and other visitor metadata must be recorded as SQL `NULL` (`nil`) unless both `track_visits` and the specific `track_*` field flag are enabled.
- Server availability: User-Agent parsing, URL validation, query forwarding, and key collision retry must run in bounded time and memory.

## Threats and mitigations

| Threat | Mitigation | Where |
| --- | --- | --- |
| XSS or unsafe redirect via `javascript:`, `data:`, `vbscript:`, `file:`, or scheme-relative URLs | `ValidateDestinationURL` parses the URL strictly with `net/url.Parse`, requires an explicit `http` or `https` scheme matching the configured allowlist (which itself permits only `http://` and `https://`), requires a non-empty host, rejects backslashes in scheme/authority, rejects empty and oversized URLs (`MaxURLLength = 8192`), and rejects all ASCII control characters (`< 0x20` and `0x7f`). Validation runs on `Builder.DestinationURL`, again after `BeforeCreate` callbacks, and again at redirect time before returning a `Location` header. | `url.go`, `builder.go`, `resolver.go` |
| HTTP response splitting / header injection via CR/LF in destination URL or forwarded query string | Destination URLs reject any ASCII control character (`\r`, `\n`, `\x00`..`\x1f`, `\x7f`). `ForwardQueryParams` parses and re-encodes incoming query parameters (preserving order and duplicate keys) and inserts them before any `#fragment`, then re-validates the resulting redirect URL before returning it. | `url.go`, `resolver.go` |
| Scheme upgrade corrupting embedded URLs in query parameters | `EnforceHTTPS` / `Builder.Secure(true)` upgrades only the leading `http://` scheme prefix (case-insensitive) to `https://` rather than replacing substrings across the entire URL. | `url.go`, `builder.go` |
| Key enumeration or prediction | `CryptoKeyGenerator` generates random keys from `crypto/rand.Reader` using unbiased rejection sampling over the deduplicated alphabet (minimum length 3, default 5; minimum 16 unique URL-safe characters). `Builder.Make` retries collisions up to `MaxKeyRetries` (default 16) both before insert and on database unique constraint violations (`db.UniqueViolation`). Deterministic Hashids encoding is only used when a caller explicitly passes a positive integer seed to `GenerateKeyUsing`. | `keygen.go`, `builder.go`, `laravelshorturl/store.go` |
| Single-use link double redemption under concurrency (TOCTOU) | `Store.ClaimAndRecordVisit` checks link existence, activation window, expiration window, and prior visit count, and inserts the visit record atomically: under a mutex in `MemoryStore` and inside `db.Transaction` with `LockForUpdate()` on the `short_urls` row in `DBStore`. | `store.go`, `resolver.go`, `laravelshorturl/store.go` |
| Browser or CDN caching a single-use or expiring redirect | The HTTP redirect handler sets `Cache-Control: no-store` on responses for single-use links and links with a `deactivated_at` timestamp, preventing shared caches from replaying an expired or consumed redirect. | `laravelshorturl/handler.go` |
| Unintended persistence of visitor IP addresses or PII | `Resolver` populates `IPAddress` (and each other tracking field) only when `shortURL.TrackVisits` is `true` and the corresponding field flag (`TrackIPAddress`, etc.) is `true`. When disabled, fields remain `nil` (SQL `NULL`). Even when `TrackVisits` is `false`, a minimal visit row (`short_url_id`, `visited_at`, all metadata `NULL`) is stored so single-use enforcement still works without collecting PII. Tests use only RFC 5737 / RFC 3849 documentation IP ranges. | `resolver.go`, `laravelshorturl/store.go` |
| Parser DoS or database column overflow from crafted `User-Agent` or `Referer` headers | The default pure-Go `UserAgentDriver` caps input at 1024 bytes and uses linear string scanning without backtracking regular expressions. Stored string fields (`ip_address`, `operating_system`, `operating_system_version`, `browser`, `browser_version`, `referer_url`, `device_type`) are stripped of control characters and bounded to fit database column limits (`255` UTF-8 bytes, `45` bytes for IP). | `useragent.go`, `resolver.go` |
| Path traversal or malformed custom `url_key` values | `Builder.URLKey` rejects empty keys, keys longer than 255 characters after encoding, control characters, and `.` / `..` segments, and URL-encodes custom keys consistently. | `builder.go`, `url.go` |
| Invalid or unsafe configuration at startup | `Config.Validate` runs on every `Builder`, `Resolver`, and `laravelshorturl.Package.Register` call, rejecting `KeyLength < 3`, non-http(s) schemes in `AllowedURLSchemes`, empty `KeySalt`, alphabets with fewer than 16 unique characters or whitespace/unsafe delimiters, and invalid `DefaultURL` when set. | `config.go`, `laravelshorturl/config.go`, `laravelshorturl/package.go` |

## Assumptions

- Operators who want to prevent open redirects to arbitrary external hosts should validate destination domains in application code or middleware before calling `Builder.Make`; this package enforces valid `http`/`https` syntax and scheme safety, not an application-specific domain allowlist.
- Rate limiting on short URL creation and redirect endpoints is configured by the application via Laravel for Go's `routing` / `middleware` stack (`Config.Middleware`).
- Trusted proxy configuration (`web.Request.IP()`) is managed by the host Laravel for Go application; this package reads `r.IP()` rather than trusting raw `X-Forwarded-For` headers directly.
- Database tables are created via `laravelshorturl.Migrations()` with a unique index on `short_urls.url_key` and a cascading foreign key on `short_url_visits.short_url_id`.

## Pre-release verification

Before releasing, run the independent `review-port` audit, the independent security review, all conformance and security tests, and the Go fuzz targets (`FuzzValidateDestinationURL`, `FuzzForwardQueryParams`, `FuzzParseUserAgent`) over their seed corpora.
