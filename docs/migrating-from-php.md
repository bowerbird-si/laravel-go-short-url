# Migrating from PHP

This page lists each ashallendesign/short-url call and its Go equivalent, for code moving from PHP.

| PHP | Go |
| --- | --- |
| Eloquent factories | Construct `shorturl.ShortURL` and `shorturl.ShortURLVisit` structs in test setup. |
| `allowed_url_schemes` | Choose HTTP, HTTPS, or both. Destinations require an absolute URL. An unsupported scheme returns `ErrInvalidDestinationURL`. |
| Unseeded `KeyGenerator` | Use the default builder for random keys from `crypto/rand`. The generator uses rejection sampling and the builder caps collision retries. For a deterministic Hashids key, pass a positive seed to `GenerateKeyUsing`. |
| `validate_config` | Start with `DefaultConfig`. `NewBuilder`, `NewResolver`, and the Laravel package validate settings during setup and return `ErrInvalidConfig` for invalid package settings. |
