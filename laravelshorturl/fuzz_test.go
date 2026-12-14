package laravelshorturl

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-short-url"
	"go.laravel.com/web"
)

func FuzzRequestKey(f *testing.F) {
	for _, segment := range []string{
		"key", "%2B", "+", "%7E", "~", "%2F", "%5c", "..", "%2e%2e",
		"%00", "%7f", "\x00", "\r\n", "%", "%ZZ", "", "a/b", "%252F",
	} {
		f.Add(segment)
	}
	f.Fuzz(func(t *testing.T, segment string) {
		decodedPath, pathErr := url.PathUnescape(segment)
		if pathErr != nil {
			decodedPath = segment
		}
		request := &http.Request{URL: &url.URL{
			Path: "/short/" + decodedPath, RawPath: "/short/" + segment,
		}}
		request.SetPathValue("shortURLKey", decodedPath)
		webReq := web.NewRequest(request)
		webReq.SetRoute(web.Route{URI: "/short/{shortURLKey}"})
		key, err := requestKey(webReq)
		if err != nil {
			return
		}

		decoded, decodeErr := url.QueryUnescape(key)
		canonical, encodeErr := shorturl.EncodeURLKey(decoded)
		input, inputErr := url.QueryUnescape(segment)
		if pathErr != nil || inputErr != nil || strings.Contains(segment, "/") || decoded != input ||
			decodeErr != nil || encodeErr != nil || canonical != key || key == "" || key == "." || key == ".." ||
			len(key) > 255 || strings.ContainsAny(key, `/?#\~`) || strings.ContainsAny(decoded, `/\`) ||
			strings.IndexFunc(decoded, func(char rune) bool { return char < 0x20 || char == 0x7f }) >= 0 {
			t.Fatalf("invalid key %q from segment %q", key, segment)
		}
	})
}
