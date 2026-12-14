package shorturl

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	other := DefaultConfig()
	other.AllowedURLSchemes[0] = "ftp://"
	if cfg.Prefix != "/short" || cfg.NormalizedPrefix() != "short" || cfg.DefaultURL != "" || cfg.AppURL != "" ||
		cfg.ForwardQueryParams || !cfg.EnforceHTTPS || cfg.KeyLength != 5 || cfg.KeySalt != `AshAllenDesign\ShortURL` ||
		cfg.Alphabet != defaultAlphabet || cfg.MaxKeyRetries != 16 || !cfg.Tracking.DefaultEnabled ||
		cfg.Tracking.Fields != (TrackingFieldsConfig{true, true, true, true, true, true, true}) ||
		strings.Join(cfg.AllowedURLSchemes, ",") != "http://,https://" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	cfg.Prefix = "/"
	if cfg.NormalizedPrefix() != "" {
		t.Fatalf("prefix = %q", cfg.NormalizedPrefix())
	}
	cfg.MaxKeyRetries = 0
	cfg.AllowedURLSchemes = []string{"HTTPS://"}
	cfg.DefaultURL = "http://links.example"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidConfig(t *testing.T) {
	cases := map[string]func(*Config){
		"key length":      func(c *Config) { c.KeyLength = 2 },
		"salt":            func(c *Config) { c.KeySalt = "" },
		"short alphabet":  func(c *Config) { c.Alphabet = "aaaaaaaaaaaaaaaa" },
		"whitespace":      func(c *Config) { c.Alphabet += " " },
		"control":         func(c *Config) { c.Alphabet += "\x7f" },
		"unicode":         func(c *Config) { c.Alphabet += "é" },
		"path":            func(c *Config) { c.Alphabet += "/" },
		"backslash":       func(c *Config) { c.Alphabet += "\\" },
		"query":           func(c *Config) { c.Alphabet += "?" },
		"fragment":        func(c *Config) { c.Alphabet += "#" },
		"escape":          func(c *Config) { c.Alphabet += "%" },
		"allowed schemes": func(c *Config) { c.AllowedURLSchemes = nil },
		"extra scheme":    func(c *Config) { c.AllowedURLSchemes = append(c.AllowedURLSchemes, "whatsapp://") },
		"default URL":     func(c *Config) { c.DefaultURL = "https:///path" },
		"maximum retries": func(c *Config) { c.MaxKeyRetries = -1 },
	}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := DefaultConfig()
			modify(&cfg)
			if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("Validate() = %v", err)
			}
		})
	}
}

func TestBaseURLsAndEncodedAlphabetLength(t *testing.T) {
	for _, suffix := range []string{"?query", "#fragment", "?", "#"} {
		for _, set := range []func(*Config, string){
			func(cfg *Config, base string) { cfg.DefaultURL = base },
			func(cfg *Config, base string) { cfg.AppURL = base },
		} {
			cfg := DefaultConfig()
			set(&cfg, "https://links.example/path"+suffix)
			if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
				t.Errorf("base URL with %q: %v", suffix, err)
			}
		}
	}
	cfg := DefaultConfig()
	cfg.Alphabet += "~"
	cfg.KeyLength = 85
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cfg.KeyLength++
	if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expanded alphabet: %v", err)
	}
}

func TestValidateDestinationURL(t *testing.T) {
	for _, raw := range []string{
		"https://example.com/p?q=1#s", "HTTP://example.com", "https://example.com:65535/", "https://[2001:db8::1]:443/",
		"https://example.com/embedded/http://another.example", "https://example.com/?q=%0D%0A",
	} {
		if err := ValidateDestinationURL(raw, httpSchemes()); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
	for _, raw := range []string{
		"javascript:alert(1)", "data:text/html,Hello", "vbscript:msgbox(1)", "file:///test",
		"//evil.example", "https://", "https:///path", "https://:443", "https:evil.example",
		" https://example.com", "https://example.com ", "https://example.com/\x7f", "https://example.com/\r\nX-Test: value",
		`https://example.com\@evil.example/`, `https:\\evil.example/`,
		"https://example.com:", "https://example.com:0", "https://example.com:abc", "https://example.com:65536",
		"https://2001:db8::1:443", "https://example.com/" + strings.Repeat("x", MaxURLLength),
	} {
		if err := ValidateDestinationURL(raw, httpSchemes()); !errors.Is(err, ErrInvalidDestinationURL) {
			t.Errorf("%q: got %v", raw[:min(100, len(raw))], err)
		}
	}
	if err := ValidateDestinationURL("", httpSchemes()); !errors.Is(err, ErrMissingDestinationURL) {
		t.Fatal(err)
	}
	if err := ValidateDestinationURL("http://example.com", []string{"HTTPS://"}); !errors.Is(err, ErrInvalidDestinationURL) {
		t.Fatal(err)
	}
	if err := ValidateDestinationURL("https://example.com", []string{"https://", "file://"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatal(err)
	}
}

func TestURLHelpers(t *testing.T) {
	input := "HTTP://example.com/path/http://path.example?url=http://query.example"
	if got := UpgradeToHTTPS(input); got != "https://"+input[len("HTTP://"):] || UpgradeToHTTPS(got) != got {
		t.Errorf("UpgradeToHTTPS = %q", got)
	}
	for prefix, expected := range map[string]string{
		"//short//": "https://links.example/short/key", "": "https://links.example/key",
	} {
		if got := BuildDefaultShortURL("https://links.example///", prefix, "key"); got != expected {
			t.Errorf("BuildDefaultShortURL = %q, want %q", got, expected)
		}
	}
	if got, err := EncodeURLKey("a b+c"); err != nil || got != "a+b%2Bc" {
		t.Errorf("EncodeURLKey = %q, %v", got, err)
	}
	for _, key := range []string{"", ".", "..", "a/b", `a\b`, "a\x00b", "a\tb", strings.Repeat("é", 43)} {
		if _, err := EncodeURLKey(key); !errors.Is(err, ErrInvalidURLKey) {
			t.Errorf("EncodeURLKey(%q) = %v", key, err)
		}
	}
}

func TestURLEncodedTilde(t *testing.T) {
	encoded, err := EncodeURLKey("a~b")
	if err != nil || encoded != "a%7Eb" {
		t.Fatalf("EncodeURLKey = %q, %v", encoded, err)
	}
	decoded, err := url.QueryUnescape(encoded)
	if err != nil || decoded != "a~b" || validateEncodedKey(encoded) != nil {
		t.Fatalf("key round-trip = %q, %v", decoded, err)
	}
	for _, key := range []string{"a~b", "a%7eb"} {
		if err := validateEncodedKey(key); !errors.Is(err, ErrInvalidURLKey) {
			t.Errorf("noncanonical key %q: %v", key, err)
		}
	}
}

func TestForwardQueryParams(t *testing.T) {
	for _, tc := range []struct{ destination, rawQuery, expected string }{
		{"https://example.com?p=existing#frag", "p=1&p=2&x=a%20b&header=\r\nX-Test: bad",
			"https://example.com?p=existing&p=1&p=2&x=a+b&header=%0D%0AX-Test%3A+bad#frag"},
		{"https://example.com?#frag", "flag&literal=a;b%26c&&", "https://example.com?flag=&literal=a%3Bb%26c#frag"},
		{"https://example.com#frag", "", "https://example.com#frag"},
		{"https://example.com?x=1&#", "x=2", "https://example.com?x=1&x=2#"},
	} {
		got, err := ForwardQueryParams(tc.destination, tc.rawQuery)
		if err != nil || got != tc.expected {
			t.Errorf("ForwardQueryParams = %q, %v, want %q", got, err, tc.expected)
		}
	}
	for _, query := range []string{"bad=%2", "bad=" + strings.Repeat("x", MaxURLLength), strings.Repeat("\n", MaxURLLength/2)} {
		if _, err := ForwardQueryParams("https://example.com", query); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("invalid query: %v", err)
		}
	}
	if _, err := ForwardQueryParams("data:text/html,example", ""); !errors.Is(err, ErrInvalidDestinationURL) {
		t.Fatal(err)
	}
}
