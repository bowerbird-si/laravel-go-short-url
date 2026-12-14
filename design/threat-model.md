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
| HTTP response splitting / header injection via CR/LF in destination URL or forwarded query string | Destination URLs reject any ASCII control character (`\r`, `\n`, `\x00`..`\x1f`, `\x7f`). `ForwardQueryParams` parses and re-encodes incoming query parameters (preserving order and duplicate keys) and inserts them before any `#fragment`, then re-validates the resulting redirect URL before returning it. Invalid or oversized forwarded queries return `400 Bad Request` with `Cache-Control: no-store`. | `url.go`, `resolver.go` |
| Scheme upgrade corrupting embedded URLs in query parameters | `EnforceHTTPS` / `Builder.Secure(true)` upgrades only the leading `http://` scheme prefix (case-insensitive) to `https://` rather than replacing substrings across the entire URL. | `url.go`, `builder.go` |
| Key enumeration or prediction | `CryptoKeyGenerator` generates random keys from `crypto/rand.Reader` using unbiased rejection sampling over the deduplicated alphabet (minimum length 3, default 5, and at least 16 unique allowed characters). `Builder.Make` retries collisions up to `MaxKeyRetries` (default 16) both before insert and on database unique constraint violations (`db.UniqueViolation`). A nested transaction isolates insert collisions from the caller's outer transaction. The 62-character default alphabet gives about 30 bits at five characters for public aliases. Use at least 22 random characters for confidential or invite links, about 131 bits on that alphabet. Positive seeds explicitly select deterministic Hashids keys. | `keygen.go`, `builder.go`, `laravelshorturl/store.go` |
| Single-use link double redemption under concurrency (TOCTOU) | Both stores sample the clock after acquiring the claim lock and check activation and expiration against that time. In `DBStore`, a row lock protects the conditional `UPDATE short_urls SET consumed_at = ? WHERE id = ? AND consumed_at IS NULL` and visit insert in one transaction. A stale PostgreSQL repeatable-read claim detects the row update through SQLSTATE `40001`, reported as exhausted. The store also checks for legacy visits whose parent has no consumption marker. `MemoryStore` keeps a separate consumption marker under its mutex. Deleting visit rows after redemption leaves the marker intact. | `store.go`, `resolver.go`, `laravelshorturl/store.go` |
| Browser or CDN caching a time-dependent response | The handler sets `Cache-Control: no-store` on single-use and expiring redirects and on availability `404` responses for missing, inactive, expired, exhausted, or invalid link keys. | `laravelshorturl/handler.go` |
| Unintended persistence of visitor IP addresses or PII | The resolver collects metadata according to the tracking switches. Both built-in stores enforce the original locked record’s switches before writing the visit, including when a custom callback supplies metadata. A visit with tracking disabled keeps its IDs and timestamps and clears all optional metadata to `nil` (SQL `NULL`). Tests use RFC 5737 and RFC 3849 documentation addresses. | `resolver.go`, `models.go`, `store.go`, `laravelshorturl/store.go` |
| Parser DoS or database column overflow from crafted metadata | The resolver caps User-Agent input at 1024 bytes before invoking any driver and caps referrer and IP input at 4096 and 128 bytes before sanitizing. The built-in driver uses string scanning without backtracking regular expressions. The resolver strips controls and invalid UTF-8 bytes and bounds stored strings to 255 bytes (45 bytes for IP). | `useragent.go`, `resolver.go` |
| Path traversal or malformed custom `url_key` values | Custom keys use PHP-compatible encoding, including `+` for spaces, `%2B` for literal plus, and `%7E` for tilde. The route decodes the path segment and re-encodes it for lookup. Empty, dot and dot-dot keys, path delimiters, ASCII controls, and keys exceeding 255 encoded bytes are rejected. `default_short_url` uses a text column so a full-length key fits alongside the base and prefix. | `builder.go`, `url.go`, `laravelshorturl/handler.go`, `laravelshorturl/migrations.go` |
| Invalid or unsafe configuration at startup | `Config.Validate` checks key length, salt, alphabet, scheme allowlist, and retry budget. It rejects alphabet and length combinations that can produce keys beyond 255 encoded bytes and rejects queries or fragments in `DefaultURL` and `AppURL`. | `config.go`, `laravelshorturl/config.go`, `laravelshorturl/package.go` |
| Post-commit listener error prevents the visitor from using a redeemed link | The handler logs the listener failure and returns the committed redirect. Listener examples log the link ID and visit ID. | `laravelshorturl/handler.go`, `docs/cookbook.md` |

## Assumptions

- Operators who want to prevent open redirects to arbitrary external hosts should validate destination domains in application code or middleware before calling `Builder.Make`; this package enforces valid `http`/`https` syntax and scheme safety, not an application-specific domain allowlist.
- Rate limiting on short URL creation and redirect endpoints is configured by the application via Laravel for Go's `routing` / `middleware` stack (`Config.Middleware`).
- Trusted proxy configuration (`web.Request.IP()`) is managed by the host Laravel for Go application; this package reads `r.IP()` rather than trusting raw `X-Forwarded-For` headers directly.
- Database tables are created via `laravelshorturl.Migrations()` with a unique index on `short_urls.url_key` and a cascading foreign key on `short_url_visits.short_url_id`.

## Pre-release verification

Before releasing, run the independent `review-port` audit, the independent security review, all conformance and security tests, and the Go fuzz targets (`FuzzValidateDestinationURL`, `FuzzForwardQueryParams`, `FuzzParseUserAgent`, `FuzzEncodeURLKey`, and `FuzzRequestKey`).
