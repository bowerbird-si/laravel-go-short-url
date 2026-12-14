package laravelshorturl_test

import (
	"context"
	"fmt"

	"github.com/bowerbird-si/laravel-go-short-url"
	"github.com/bowerbird-si/laravel-go-short-url/laravelshorturl"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
)

func ExampleNew() {
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_URL": "https://links.example"}),
		Packages: []laravel.Package{laravelshorturl.New(func(cfg *laravelshorturl.Config) {
			cfg.Store = shorturl.NewMemoryStore()
			cfg.Tracking.DefaultEnabled = false
		})},
	})
	if err != nil {
		panic(err)
	}
	defer app.Close()

	ctx := app.Context(context.Background())
	builder, err := laravelshorturl.NewBuilder(ctx)
	if err != nil {
		panic(err)
	}
	link, err := builder.DestinationURL("https://example.com/article").URLKey("article").Make(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(link.DefaultShortURL)
	// Output: https://links.example/short/article
}

func ExampleRoutes() {
	options := laravel.Options{
		Packages: []laravel.Package{laravelshorturl.New(func(cfg *laravelshorturl.Config) {
			cfg.DisableDefaultRoute = true
			cfg.Prefix = "/s"
		})},
		Routes: laravel.Routes{
			Bare: func(route *routing.Router, _ *config.Config) {
				laravelshorturl.Routes(route, "/s")
			},
		},
	}
	_ = options // Pass to laravel.New with the application's database settings.
}
