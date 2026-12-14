package laravelshorturl

import (
	"errors"
	"log/slog"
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
		return uncacheableError(http.StatusNotFound)
	}
	res, err := s.Resolve(r, key, shorturl.VisitInput{
		IPAddress:  r.IP(),
		UserAgent:  r.UserAgent(),
		RefererURL: r.Header.Get("Referer"),
		RawQuery:   r.URL.RawQuery,
	})
	switch {
	case err != nil && res != nil:
		slog.ErrorContext(r, "short URL visited listener failed", "short_url_id", res.ShortURL.ID, "visit_id", res.Visit.ID)
	case errors.Is(err, shorturl.ErrInvalidQuery):
		return uncacheableError(http.StatusBadRequest)
	case errors.Is(err, shorturl.ErrNotFound),
		errors.Is(err, shorturl.ErrSingleUseExhausted),
		errors.Is(err, shorturl.ErrNotActivated),
		errors.Is(err, shorturl.ErrDeactivated):
		return uncacheableError(http.StatusNotFound)
	case err != nil:
		return web.Fail(err)
	}
	response := web.Redirect(res.RedirectURL).WithStatus(res.StatusCode)
	if res.ShortURL.SingleUse || res.ShortURL.DeactivatedAt != nil {
		response.WithHeader("Cache-Control", "no-store")
	}
	return response
}

func uncacheableError(status int) *web.Response {
	return web.Fail(&web.Error{Status: status, Header: http.Header{"Cache-Control": {"no-store"}}})
}

func requestKey(r *web.Request) (string, error) {
	// The router path-unescapes the parameter. Short URL keys use query
	// escaping, where a raw + represents a space and %2B a literal plus.
	path := r.URL.EscapedPath()
	if r.URL.RawPath != "" && path != r.URL.RawPath {
		return "", shorturl.ErrInvalidURLKey
	}
	segment := routeParamSegment(path, r.Route().URI, "shortURLKey")
	key := r.PathValue("shortURLKey")
	if decoded, err := url.PathUnescape(segment); err != nil {
		return "", shorturl.ErrInvalidURLKey
	} else if decoded == key {
		key, err = url.QueryUnescape(segment)
		if err != nil {
			return "", shorturl.ErrInvalidURLKey
		}
	}
	return shorturl.EncodeURLKey(key)
}

func routeParamSegment(escapedPath, routeURI, param string) string {
	if routeURI != "" {
		routeParts := strings.Split(strings.Trim(routeURI, "/"), "/")
		pathParts := strings.Split(strings.Trim(escapedPath, "/"), "/")
		placeholder := "{" + param + "}"
		prefix := "{" + param + ":"
		for i, part := range routeParts {
			if (part == placeholder || strings.HasPrefix(part, prefix)) && i < len(pathParts) {
				return pathParts[i]
			}
		}
	}
	return escapedPath[strings.LastIndexByte(escapedPath, '/')+1:]
}
