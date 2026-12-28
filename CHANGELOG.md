# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-short-url v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-short-url@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-short-url v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-short-url v0.1.0
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-short-url@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-short-url v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.0] - 2026-12-14

Initial release: Go port of `ashallendesign/short-url` v8.6.0. Requires `go.laravel.com` v0.3.0 for the `laravelshorturl` adapter; the root `shorturl` core package uses only the Go standard library.

### Added

- Framework-free `shorturl` core package with fluent `Builder`, atomic `Resolver`, `MemoryStore`, strict HTTP(S) destination URL validation, scheme-only HTTPS upgrades, fragment-safe ordered query parameter forwarding, `crypto/rand` key generation with unbiased rejection sampling and collision retry, pure-Go Hashids for explicit `GenerateKeyUsing(seed)`, PHP-compatible `urlencode` key handling, and a bounded pure-Go `DefaultUserAgentDriver`.
- `laravelshorturl` Laravel for Go v0.3.0 adapter with `go.laravel.com/schema` migrations (`short_urls`, `short_url_visits`, and `consumed_at` upgrade/backfill migration), `DBStore` with locking single-use claims and savepoint-isolated collision retries, configurable redirect routes (`short-url.invoke`), `Cache-Control: no-store` on availability 404s and restricted redirects, and post-commit `ShortURLVisited` events.
- Full PHP parity conformance suite verified against 85 PHP-generated fixtures across 54 covered and 4 documented diverged abilities (see [Migrating from PHP](docs/migrating-from-php.md)).
- User documentation under `docs/`, compiled cookbook tests, threat model (`design/threat-model.md`), and five Go fuzz targets.
