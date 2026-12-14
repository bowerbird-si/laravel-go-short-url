package laravelshorturl

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/bowerbird-si/laravel-go-short-url"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Handler implements PHP's ShortURLController using the application's service.
// Custom routes supply a shortURLKey path parameter.
func Handler(r *web.Request) *web.Response {
	return From(r).Handler(r)
}

// Routes registers PHP's short-url.invoke GET route with the given prefix and middleware.
// Use an empty prefix to serve short links from the site root.
func Routes(route *routing.Router, prefix string, middleware ...web.Middleware) {
	pattern := "/{shortURLKey}"
	if prefix = strings.Trim(prefix, "/"); prefix != "" {
		pattern = "/" + prefix + pattern
	}
	route.Get(pattern, Handler).Name("short-url.invoke").Middleware(middleware...)
}

// Handler serves PHP's ShortURLController redirect for one shortURLKey.
func (s *Service) Handler(r *web.Request) *web.Response {
	key, err := requestKey(r)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	res, err := s.Resolve(r, key, shorturl.VisitInput{
		IPAddress:  r.IP(),
		UserAgent:  r.UserAgent(),
		RefererURL: r.Header.Get("Referer"),
		RawQuery:   r.URL.RawQuery,
	})
	switch {
	case errors.Is(err, shorturl.ErrNotFound),
		errors.Is(err, shorturl.ErrSingleUseExhausted),
		errors.Is(err, shorturl.ErrNotActivated),
		errors.Is(err, shorturl.ErrDeactivated):
		return web.Abort(http.StatusNotFound)
	case err != nil:
		return web.Fail(err)
	}
	response := web.Redirect(res.RedirectURL).WithStatus(res.StatusCode)
	if res.ShortURL.SingleUse || res.ShortURL.DeactivatedAt != nil {
		response.WithHeader("Cache-Control", "no-store")
	}
	return response
}

func requestKey(r *web.Request) (string, error) {
	key := r.PathValue("shortURLKey")
	// The router path-unescapes the parameter. Short URL keys use query
	// escaping, where a raw + represents a space and %2B a literal plus.
	path := r.URL.EscapedPath()
	segment := path[strings.LastIndexByte(path, '/')+1:]
	if decoded, err := url.PathUnescape(segment); err == nil && decoded == key {
		if decoded, err := url.QueryUnescape(segment); err == nil {
			key = decoded
		}
	}
	return shorturl.EncodeURLKey(key)
}
