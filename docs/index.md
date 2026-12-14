# laravel-go-short-url

Go port of [`ashallendesign/short-url`](https://github.com/ash-jc-allen/short-url): short URLs with database storage, redirect routes, single-use and expiring links, visit tracking, and query forwarding for Laravel for Go.

It stores shortened links and visits in SQL tables through `go.laravel.com/db` and `go.laravel.com/schema`, generates random keys with `crypto/rand` and collision retry, validates HTTP(S) destinations at creation and redirect time, and ships a stdlib-only core package (`shorturl`) alongside the Laravel adapter (`laravelshorturl`).

| If you want to... | Read |
| --- | --- |
| Install the module, run migrations, and serve your first short URL | [Getting started](getting-started.md) |
| Configure prefixes, HTTPS upgrades, key generation, and visit tracking | [Configuration](configuration.md) |
| Follow end-to-end recipes for single-use links, expiring links, events, and custom routes | [Cookbook](cookbook.md) |
| Map PHP config keys, builder methods, and models to Go | [Migrating from PHP](migrating-from-php.md) |
| Diagnose validation, collision, migration, or 404 redirect errors | [Troubleshooting](troubleshooting.md) |
| Review trust boundaries, destination validation, key entropy, and IP privacy | [Security](security.md) |

See the [README](../README.md#differences-from-php) for the summary of every deliberate difference from the PHP package.

Community package, not affiliated with Laravel.
