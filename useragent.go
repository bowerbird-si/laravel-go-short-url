// Provenance: ported from the UserAgentDriver interface and Resolver device classification in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import "strings"

const maxUserAgentLength = 1024

// UserAgentDriver parses a User-Agent, corresponding to PHP's UserAgentDriver.
type UserAgentDriver interface {
	// Parse combines PHP's UserAgentDriver::usingUserAgentString and its metadata accessors.
	Parse(userAgent string) UserAgentInfo
}

// UserAgentInfo holds the metadata returned by PHP's UserAgentDriver accessors.
type UserAgentInfo struct {
	// OperatingSystem is the result of PHP's UserAgentDriver::getOperatingSystem.
	OperatingSystem string
	// OperatingSystemVersion is the result of PHP's UserAgentDriver::getOperatingSystemVersion.
	OperatingSystemVersion string
	// Browser is the result of PHP's UserAgentDriver::getBrowser.
	Browser string
	// BrowserVersion is the result of PHP's UserAgentDriver::getBrowserVersion.
	BrowserVersion string
	// DeviceType is the result of PHP's Resolver::guessDeviceType.
	DeviceType string
}

// IsDesktop corresponds to PHP's UserAgentDriver::isDesktop.
func (info UserAgentInfo) IsDesktop() bool { return info.DeviceType == DeviceTypeDesktop }

// IsMobile corresponds to PHP's UserAgentDriver::isMobile.
func (info UserAgentInfo) IsMobile() bool { return info.DeviceType == DeviceTypeMobile }

// IsTablet corresponds to PHP's UserAgentDriver::isTablet.
func (info UserAgentInfo) IsTablet() bool { return info.DeviceType == DeviceTypeTablet }

// IsRobot corresponds to PHP's UserAgentDriver::isRobot.
func (info UserAgentInfo) IsRobot() bool { return info.DeviceType == DeviceTypeRobot }

// DefaultUserAgentDriver is a bounded Go counterpart of PHP's ParserPhpDriver.
type DefaultUserAgentDriver struct{}

// Parse inspects at most 1024 bytes with linear string scans.
// An unrecognized agent such as "INVALID" returns empty metadata.
func (DefaultUserAgentDriver) Parse(userAgent string) UserAgentInfo {
	agent := strings.ToLower(userAgent[:min(len(userAgent), maxUserAgentLength)])
	for _, bot := range []struct{ token, name string }{
		{"googlebot-image/", "Googlebot Image"},
		{"googlebot/", "Googlebot"},
		{"bingbot/", "Bingbot"},
		{"duckduckbot/", "DuckDuckBot"},
	} {
		if version := agentVersion(agent, bot.token); version != "" {
			return UserAgentInfo{Browser: bot.name, BrowserVersion: version, DeviceType: DeviceTypeRobot}
		}
	}
	if version := agentVersion(agent, "ucweb"); version != "" {
		return UserAgentInfo{
			Browser:        "UC Browser",
			BrowserVersion: versionComponents(version, 2),
			DeviceType:     DeviceTypeMobile,
		}
	}

	info := parseAgentOS(agent)
	for _, product := range []struct{ token, name string }{
		{"edg/", "Edge"},
		{"opr/", "Opera"},
		{"firefox/", "Firefox"},
		{"fxios/", "Firefox"},
		{"chrome/", "Chrome"},
		{"crios/", "Chrome"},
		{"msie ", "Internet Explorer"},
	} {
		if version := agentVersion(agent, product.token); version != "" {
			info.Browser = product.name
			info.BrowserVersion = version
			if product.name == "Chrome" {
				info.BrowserVersion = versionComponents(version, 1)
			}
			return info
		}
	}
	if strings.Contains(agent, "safari/") {
		if version := agentVersion(agent, "version/"); version != "" {
			info.Browser = "Safari"
			info.BrowserVersion = version
		}
	}
	return info
}

func parseAgentOS(agent string) UserAgentInfo {
	switch {
	case strings.Contains(agent, "ipad"):
		return UserAgentInfo{"iOS", agentVersion(agent, "cpu os "), "", "", DeviceTypeTablet}
	case strings.Contains(agent, "iphone") || strings.Contains(agent, "ipod"):
		return UserAgentInfo{"iOS", agentVersion(agent, "iphone os "), "", "", DeviceTypeMobile}
	case strings.Contains(agent, "android"):
		device := DeviceTypeTablet
		if strings.Contains(agent, "mobile") && !strings.Contains(agent, "nexus 9") && !strings.Contains(agent, "tablet") {
			device = DeviceTypeMobile
		}
		return UserAgentInfo{"Android", agentVersion(agent, "android "), "", "", device}
	case strings.Contains(agent, "mac os x") || strings.Contains(agent, "macintosh"):
		return UserAgentInfo{OperatingSystem: "OS X", DeviceType: DeviceTypeDesktop}
	case strings.Contains(agent, "windows nt"):
		return UserAgentInfo{"Windows", agentVersion(agent, "windows nt "), "", "", DeviceTypeDesktop}
	case strings.Contains(agent, "linux"):
		return UserAgentInfo{OperatingSystem: "Linux", DeviceType: DeviceTypeDesktop}
	default:
		return UserAgentInfo{}
	}
}

func agentVersion(agent, token string) string {
	_, version, found := strings.Cut(agent, token)
	if !found || len(version) == 0 || version[0] < '0' || version[0] > '9' {
		return ""
	}
	end := 0
	for end < len(version) {
		c := version[end]
		if (c < '0' || c > '9') && c != '.' && c != '_' {
			break
		}
		end++
	}
	return strings.ReplaceAll(strings.TrimRight(version[:end], "._"), "_", ".")
}

func versionComponents(version string, count int) string {
	for i := range len(version) {
		if version[i] == '.' {
			count--
			if count == 0 {
				return version[:i]
			}
		}
	}
	return version
}
