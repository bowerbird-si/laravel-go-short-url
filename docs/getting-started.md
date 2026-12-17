# Getting started

Install `laravel-go-short-url`, register the Laravel for Go package, run its database migrations, and create and serve your first shortened URL.

## Prerequisites

- Go 1.27 or newer.
- A Laravel for Go (`go.laravel.com` v0.4.0) application with a configured database driver (`sqlite`, `postgres`, or `mysql`) when using `laravelshorturl`.
- No database or framework dependency is required if you only import the root `shorturl` core package.

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-short-url
```

## Quick start with the core package

The root package `shorturl` uses only the Go standard library. Use `MemoryStore`, `NewBuilder`, and `NewResolver` directly in any Go service, CLI, or test:

```go
package main

import (
	"context"
	"fmt"

	"github.com/bowerbird-si/laravel-go-short-url"
)

func main() {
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
}
```

## Set up the Laravel for Go adapter

Register `laravelshorturl.New()` in `laravel.Options.Packages`. Registration adds the `short_urls` and `short_url_visits` migrations, binds the application's `*laravelshorturl.Service`, and registers the default `GET /short/{shortURLKey}` route named `short-url.invoke`:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelshorturl.New(),
	},
})
```

Run your application's `migrate` command so `go.laravel.com/db` creates the `short_urls` and `short_url_visits` tables:

```shellscript
go run . migrate
```

Inside any request handler, command, or job context, build a link with `laravelshorturl.NewBuilder(ctx)`:

```go
func createLink(r *web.Request) *web.Response {
	builder, err := laravelshorturl.NewBuilder(r)
	if err != nil {
		return web.Fail(err)
	}
	link, err := builder.
		DestinationURL("https://example.com/welcome").
		Make(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(map[string]string{
		"short_url": link.DefaultShortURL,
		"url_key":   link.URLKey,
	})
}
```

Visiting `GET /short/<url_key>` redirects to `https://example.com/welcome` with HTTP `301 Moved Permanently`, records the visit row, and dispatches `laravelshorturl.ShortURLVisited` after the database transaction commits.

## Next

- Read [Configuration](configuration.md) to adjust prefixes, HTTPS enforcement, key length, and visit tracking fields.
- Read [Cookbook](cookbook.md) for single-use links, expiring links, custom routes, and event listeners.
- Read [Security](security.md) before accepting destination URLs from untrusted users.
