# laravel-go-short-url

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-short-url/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-short-url/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-short-url) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-short-url/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2085%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`ashallendesign/short-url`](https://github.com/ash-jc-allen/short-url): short URLs with database storage, redirect routes, single-use and expiring links, visit tracking, and query forwarding.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-short-url
```

```go
package shorturl_test

import (
	"context"
	"fmt"

	"github.com/bowerbird-si/laravel-go-short-url"
)

func Example() {
	ctx := context.Background()
	store := shorturl.NewMemoryStore()
	cfg := shorturl.DefaultConfig()
	cfg.AppURL = "https://links.example"
	cfg.Tracking.DefaultEnabled = false

	builder, err := shorturl.NewBuilder(store, cfg)
	if err != nil {
		panic(err)
	}
	link, err := builder.DestinationURL("https://example.com/guide").
		URLKey("guide").
		ForwardQueryParams(true).
		Make(ctx)
	if err != nil {
		panic(err)
	}

	resolver, err := shorturl.NewResolver(store, cfg)
	if err != nil {
		panic(err)
	}
	redirect, err := resolver.Resolve(ctx, link.URLKey, shorturl.VisitInput{RawQuery: "chapter=2"})
	if err != nil {
		panic(err)
	}
	fmt.Println(link.DefaultShortURL)
	fmt.Println(redirect.StatusCode, redirect.RedirectURL)
	// Output:
	// https://links.example/short/guide
	// 301 https://example.com/guide?chapter=2
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [ashallendesign/short-url](https://github.com/ash-jc-allen/short-url) 8.6.0 (commit `22f4df630f3b`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 58 | 54 | 4 | 0 | 85 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-short-url/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- Construct `shorturl.ShortURL` and `shorturl.ShortURLVisit` structs directly for test data in place of Eloquent model factories.
- Destinations must be absolute HTTP or HTTPS URLs. The scheme allowlist rejects custom schemes, including `javascript:` and `data:`.
- Unseeded keys use `crypto/rand` with unbiased rejection sampling and bounded collision retries. Explicit positive seeds use Hashids.
- `NewBuilder`, `NewResolver`, and the Laravel package's `Register` always validate configuration.
- HTTPS enforcement changes only the destination scheme. An embedded `http://` in the path or query is preserved.
- Query forwarding inserts the incoming query before any fragment. Go preserves every occurrence of an incoming key such as `?x=1&x=2`. PHP's `Request::query()` keeps the last value.
- The pure-Go `DefaultUserAgentDriver` handles major browser, OS, and device patterns and covers the eight PHP conformance fixtures. Supply a custom `shorturl.UserAgentDriver` if you need full `whichbrowser/parser` coverage.
- Each `ToRecord()` call builds a fresh candidate without retaining a generated key on the builder. `Make()` generates and persists a key with collision retry for random keys.
- `BeforeCreate` mutates typed `shorturl.ShortURL` fields, which are revalidated before insertion. PHP's callback can mutate arbitrary Eloquent attributes.
- Single-use claims and visit inserts are atomic, including when visitor metadata tracking is disabled.
- `ResetOptions` restores all builder options to configured defaults and clears callbacks, seeds, and pending validation errors.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-short-url/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-short-url` | `go.laravel.com` v0.7.0 | v0.7.0 | v0.7.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
61 tests · 85 PHP fixtures · 5 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-short-url`](https://github.com/bowerbird-si/laravel-rust-short-url): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [ashallendesign/short-url](https://github.com/ash-jc-allen/short-url). Its licence notice is in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
