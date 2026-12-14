package shorturl

import (
	"net/url"
	"strings"
	"testing"
)

func FuzzValidateDestinationURL(f *testing.F) {
	for _, raw := range []string{
		"https://example.com/p?q=1", "HTTP://example.com:80/", "//evil.example", "https:///path",
		"https://example.com/\r\nX-Test: value", `https://example.com\@evil.example/`,
		"javascript:alert(1)", "data:text/html,Example", "vbscript:msgbox(1)", "file:///test",
		"https://example.com:65536", "https://[2001:db8::1]:443/",
	} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if ValidateDestinationURL(raw, httpSchemes()) != nil {
			return
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
			len(raw) > MaxURLLength || hasASCIIControl(raw) ||
			strings.TrimSpace(raw) != raw || strings.ContainsRune(u.Host, '\\') {
			t.Fatalf("unsafe destination accepted: %q", raw)
		}
	})
}

func FuzzForwardQueryParams(f *testing.F) {
	f.Add("https://example.com?old=1#section", "dup=1&dup=2")
	f.Add("https://example.com", "x=\r\nX-Test: header")
	f.Add("https://example.com#fragment", "x=%0d%0a#embedded")
	f.Add("https://example.com", "x=%")
	f.Add("https://example.com?#", "a=b&")
	f.Add("javascript:alert(1)", "x=1")
	f.Fuzz(func(t *testing.T, destination, incoming string) {
		result, err := ForwardQueryParams(destination, incoming)
		if err != nil {
			return
		}
		if err := ValidateDestinationURL(result, httpSchemes()); err != nil {
			t.Fatalf("unsafe redirect accepted: %q", result)
		}
		original, _ := url.Parse(destination)
		forwarded, _ := url.Parse(result)
		if original.Scheme != forwarded.Scheme || original.Host != forwarded.Host ||
			original.EscapedPath() != forwarded.EscapedPath() || original.EscapedFragment() != forwarded.EscapedFragment() ||
			!strings.HasPrefix(forwarded.RawQuery, original.RawQuery) {
			t.Fatalf("forwarding altered the destination: %q -> %q", destination, result)
		}
	})
}

func FuzzParseUserAgent(f *testing.F) {
	for _, agent := range []string{
		"", "INVALID", "Mozilla/5.0 (iPad; CPU OS 17_4_1 like Mac OS X)",
		"Googlebot-Image/1.0", "Mozilla/4.0 Opera/UCWEB7.0.2.37/28/999",
		strings.Repeat("x", 1024) + "Googlebot/2.1", "\x00\xff\r\nChrome/123",
	} {
		f.Add(agent)
	}
	f.Fuzz(func(t *testing.T, agent string) {
		driver := DefaultUserAgentDriver{}
		result := driver.Parse(agent)
		if result != driver.Parse(agent[:min(len(agent), 1024)]) {
			t.Fatal("parser read beyond its input limit")
		}
		if result.IsRobot() && (result.OperatingSystem != "" || result.OperatingSystemVersion != "") {
			t.Fatalf("robot has operating-system metadata: %+v", result)
		}
		for _, field := range []string{result.OperatingSystem, result.OperatingSystemVersion, result.Browser, result.BrowserVersion, result.DeviceType} {
			if hasASCIIControl(field) || len(field) > 1024 {
				t.Fatalf("unsafe user-agent field: %q", field)
			}
		}
	})
}

func FuzzEncodeURLKey(f *testing.F) {
	for _, key := range []string{"abc", "my key", "a+b", "a~b", ".", "..", "a/b", `a\b`, "%2F", "\r\n", "\x00", ""} {
		f.Add(key)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		key, err := EncodeURLKey(raw)
		if err != nil {
			return
		}
		decoded, err := url.QueryUnescape(key)
		if err != nil || decoded != raw || key == "" || key == "." || key == ".." ||
			len(key) > 255 || strings.ContainsAny(key, `/?#\`) || hasASCIIControl(decoded) ||
			strings.ContainsAny(decoded, `/\`) || validateEncodedKey(key) != nil {
			t.Fatalf("invalid encoded key %q from %q", key, raw)
		}
	})
}
