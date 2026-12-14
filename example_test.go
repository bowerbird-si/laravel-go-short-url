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
