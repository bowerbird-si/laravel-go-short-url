// Provenance: ported from Builder and ShortURLController in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import (
	"net/url"
	"strconv"
	"strings"
)

// MaxURLLength is the maximum destination or redirect URL length in bytes.
const MaxURLLength = 8192

const maxURLKeyLength = 255

// ValidateDestinationURL checks an absolute HTTP(S) destination against the scheme
// allowlist, extending the checks in PHP's Builder::destinationUrl.
func ValidateDestinationURL(rawURL string, allowedSchemes []string) error {
	if !validSchemes(allowedSchemes) {
		return ErrInvalidConfig
	}
	if rawURL == "" {
		return ErrMissingDestinationURL
	}
	if len(rawURL) > MaxURLLength || hasASCIIControl(rawURL) || strings.TrimSpace(rawURL) != rawURL {
		return ErrInvalidDestinationURL
	}
	scheme, rest, ok := strings.Cut(rawURL, "://")
	if !ok {
		return ErrInvalidDestinationURL
	}
	allowed := false
	for _, candidate := range allowedSchemes {
		if strings.EqualFold(scheme+"://", candidate) {
			allowed = true
			break
		}
	}
	if !allowed {
		return ErrInvalidDestinationURL
	}

	authority, _, _ := strings.Cut(rest, "/")
	if end := strings.IndexAny(authority, "?#"); end >= 0 {
		authority = authority[:end]
	}
	if strings.ContainsRune(authority, '\\') {
		return ErrInvalidDestinationURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" || !validURLPort(parsed) {
		return ErrInvalidDestinationURL
	}
	return nil
}

func validURLPort(parsed *url.URL) bool {
	host := parsed.Host
	if strings.HasPrefix(host, "[") {
		end := strings.LastIndexByte(host, ']')
		if end < 0 {
			return false
		}
		host = host[end+1:]
	} else if strings.Count(host, ":") > 1 {
		return false
	}
	if !strings.ContainsRune(host, ':') {
		return true
	}

	port, err := strconv.ParseUint(parsed.Port(), 10, 16)
	return err == nil && port > 0
}

// UpgradeToHTTPS applies PHP's Builder::secure to the leading HTTP scheme.
func UpgradeToHTTPS(rawURL string) string {
	const httpPrefix = "http://"
	if len(rawURL) >= len(httpPrefix) && strings.EqualFold(rawURL[:len(httpPrefix)], httpPrefix) {
		return "https://" + rawURL[len(httpPrefix):]
	}
	return rawURL
}

// BuildDefaultShortURL joins a base, prefix, and encoded key as in PHP's Builder::buildDefaultShortUrl.
func BuildDefaultShortURL(baseURL, prefix, urlKey string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	prefix = strings.Trim(prefix, "/")
	if prefix == "" {
		return baseURL + "/" + urlKey
	}
	return baseURL + "/" + prefix + "/" + urlKey
}

// EncodeURLKey encodes a single route key as PHP's Builder::urlKey does with urlencode.
// For example, "my key" becomes "my+key".
func EncodeURLKey(key string) (string, error) {
	if key == "" || key == "." || key == ".." || len(key) > maxURLKeyLength ||
		hasASCIIControl(key) || strings.ContainsAny(key, `/\`) {
		return "", ErrInvalidURLKey
	}
	const hex = "0123456789ABCDEF"
	var encoded strings.Builder
	encoded.Grow(len(key))
	for i := range len(key) {
		c := key[i]
		switch {
		case isURLKeyLiteral(c):
			encoded.WriteByte(c)
		case c == ' ':
			encoded.WriteByte('+')
		default:
			encoded.WriteByte('%')
			encoded.WriteByte(hex[c>>4])
			encoded.WriteByte(hex[c&15])
		}
	}
	if encoded.Len() > maxURLKeyLength {
		return "", ErrInvalidURLKey
	}
	return encoded.String(), nil
}

func isURLKeyLiteral(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
		c == '-' || c == '_' || c == '.'
}

func validateEncodedKey(key string) error {
	if len(key) > maxURLKeyLength {
		return ErrInvalidURLKey
	}
	decoded, err := url.QueryUnescape(key)
	if err != nil {
		return ErrInvalidURLKey
	}
	canonical, err := EncodeURLKey(decoded)
	if err != nil || canonical != key {
		return ErrInvalidURLKey
	}
	return nil
}

// ForwardQueryParams appends ordered query pairs before the fragment, corresponding
// to PHP's ShortURLController::forwardQueryParams. Both URLs must fit MaxURLLength.
func ForwardQueryParams(destinationURL, rawQuery string) (string, error) {
	if err := ValidateDestinationURL(destinationURL, httpSchemes()); err != nil {
		return "", err
	}
	if rawQuery == "" {
		return destinationURL, nil
	}
	if len(rawQuery) > MaxURLLength {
		return "", ErrInvalidQuery
	}

	base, fragment, hasFragment := strings.Cut(destinationURL, "#")
	var result strings.Builder
	result.WriteString(base)
	separator := "?"
	if _, existing, hasQuery := strings.Cut(base, "?"); hasQuery {
		separator = ""
		if existing != "" && !strings.HasSuffix(existing, "&") {
			separator = "&"
		}
	}
	for part := range strings.SplitSeq(rawQuery, "&") {
		if part == "" {
			continue
		}
		key, value, _ := strings.Cut(part, "=")
		key, keyErr := url.QueryUnescape(key)
		value, valueErr := url.QueryUnescape(value)
		if keyErr != nil || valueErr != nil {
			return "", ErrInvalidQuery
		}
		result.WriteString(separator)
		result.WriteString(url.QueryEscape(key))
		result.WriteByte('=')
		result.WriteString(url.QueryEscape(value))
		separator = "&"
		if result.Len() > MaxURLLength {
			return "", ErrInvalidQuery
		}
	}
	if hasFragment {
		result.WriteByte('#')
		result.WriteString(fragment)
	}
	redirect := result.String()
	if err := ValidateDestinationURL(redirect, httpSchemes()); err != nil {
		return "", ErrInvalidQuery
	}
	return redirect, nil
}

func hasASCIIControl(value string) bool {
	for i := range len(value) {
		if value[i] < 0x20 || value[i] == 0x7f {
			return true
		}
	}
	return false
}
