# Troubleshooting

Diagnose and resolve common validation, database migration, routing, collision, and startup errors in `laravel-go-short-url`.

## Sentinel errors reference

| Error | Cause | Fix |
| --- | --- | --- |
| `shorturl.ErrInvalidConfig` | Invalid `KeyLength` (`< 3` or `> 255`), empty `KeySalt`, alphabet with fewer than 16 unique safe ASCII characters, non-HTTP(S) entry in `AllowedURLSchemes`, invalid `DefaultURL`/`AppURL`, negative `MaxKeyRetries`, or unknown `Connection`. | Check the wrapped error message and fix your `SHORT_URL_*` environment variables or `Config` callback. |
| `shorturl.ErrMissingDestinationURL` | `Builder.Make` or `Builder.ToRecord` called without setting `DestinationURL`. | Call `builder.DestinationURL("https://...")` before `Make`. |
| `shorturl.ErrInvalidDestinationURL` | Destination is not a valid `http://` or `https://` URL, uses a disallowed scheme (`javascript:`, `data:`, etc.), lacks a host, contains ASCII control characters or authority backslashes, or exceeds `MaxURLLength` (`8192`). | Validate and normalize user-provided URLs to absolute `http://` or `https://` URLs before calling `DestinationURL`. |
| `shorturl.ErrInvalidQuery` | A forwarded query contains invalid percent escapes or exceeds the size limit by itself or after appending to the destination. | Send a correctly escaped, shorter query. The handler returns `400 Bad Request` without consuming the link. |
| `shorturl.ErrInvalidRedirectStatusCode` | `RedirectStatusCode` is outside `300..399`. | Pass a valid 3xx status such as `http.StatusMovedPermanently` (`301`) or `http.StatusFound` (`302`). |
| `shorturl.ErrInvalidActivationTime` | `ActivateAt` is zero or in the past relative to the builder clock. | Pass a timestamp at or after `now`, or omit `ActivateAt` to activate immediately. |
| `shorturl.ErrInvalidDeactivationTime` | `DeactivateAt` is zero, in the past, or earlier than `ActivateAt`. | Pass a future timestamp that is equal to or after `ActivateAt`. |
| `shorturl.ErrInvalidURLKey` | Explicit `URLKey` is empty, `.`, `..`, contains `/` or `\` or control characters, or exceeds 255 bytes after URL encoding. | Supply a single path-segment key without slashes or control characters. |
| `shorturl.ErrInvalidSeed` | Negative seed passed to `GenerateKeyUsing`. | Pass a positive integer seed (or `0` to use random generation). |
| `shorturl.ErrKeyExists` | An explicit `URLKey` or deterministic `GenerateKeyUsing(seed)` already exists in the store. | Choose another key, or omit `URLKey` and `GenerateKeyUsing` to use random generation with collision retry. |
| `shorturl.ErrKeyGenerationFailed` | Entropy read failed, custom `KeyGenerator` returned an error, or random generation exhausted `MaxKeyRetries`. | Increase `KeyLength` or `MaxKeyRetries`, or inspect your custom `KeyGenerator`. |
| `shorturl.ErrNotFound` | No `ShortURL` matches the key or ID. | Check the key and verify the record exists on the configured database connection. |
| `shorturl.ErrSingleUseExhausted` | A `SingleUse` link is already consumed or has a visit recorded before its consumption marker was set. | The HTTP handler returns `404 Not Found` with `Cache-Control: no-store`. |
| `shorturl.ErrNotActivated` | Current time is before `ActivatedAt`. | Expected behavior; wait until `ActivatedAt` or inject a test clock. |
| `shorturl.ErrDeactivated` | Current time is after `DeactivatedAt`. | Expected behavior; create a new link or extend `DeactivatedAt`. |

## Redirect route returns 404 for an existing link

**Cause:** One of four conditions applies:
1. `SHORT_URL_DISABLE_DEFAULT_ROUTE=true` is set and no manual route was mounted.
2. `SHORT_URL_PREFIX` does not match the path you requested (remember `SHORT_URL_PREFIX=/` serves links at `/{shortURLKey}`).
3. The link is not yet active (`now < activated_at`), has expired (`now > deactivated_at`), or is `single_use` and already redeemed.
4. The custom `URLKey` was saved with spaces or special characters and requested with mismatched encoding.

**Fix:** Query `laravelshorturl.FindByKey(ctx, key)` and `laravelshorturl.Visits(ctx, link.ID)` to inspect `ActivatedAt`, `DeactivatedAt`, `SingleUse`, and existing visits. For database-backed links, check `short_urls.consumed_at` even if visit retention has removed older visits. Verify your configured prefix with `laravelshorturl.From(ctx).Config().NormalizedPrefix()`.

## Root prefix works in Go callbacks but not in `.env`

**Cause:** `go.laravel.com/config.Env` treats blank `.env` values (`SHORT_URL_PREFIX=`) as unset, leaving the default `/short` prefix active.

**Fix:** Set `SHORT_URL_PREFIX=/` in `.env` (or `cfg.Prefix = ""` in a `laravelshorturl.New` callback). `NormalizedPrefix()` trims `/` to `""`, registering `GET /{shortURLKey}`.

## Named database connection fails on migration or query

**Cause:** `SHORT_URL_CONNECTION` is set to a named connection, but `go run . migrate` ran only on the default connection.

**Fix:** Ensure the named connection is declared in `config.Database.Connections` and run `go run . migrate --database=<connection>` so the `short_urls` and `short_url_visits` tables exist on that connection.

## Redirect returns 500 instead of 301/302

**Cause:** A database operation failed, or the stored destination URL or redirect status failed validation.

**Fix:** Check your application logs for the underlying error. The resolver validates the stored destination and status before the handler sends a `Location` header. If a `ShortURLVisited` listener fails after commit, the handler logs the failure and sends the redirect.
