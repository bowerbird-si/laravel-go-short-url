package shorturl

import (
	"strings"
	"testing"
)

// Provenance: ported from ResolverTest::trackingFieldsProvider in ashallendesign/short-url 8.6.0 (MIT).
func TestDefaultUserAgentDriverPHPVectors(t *testing.T) {
	cases := []struct {
		name, agent string
		info        UserAgentInfo
	}{
		{
			"Firefox",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:125.0) Gecko/20100101 Firefox/125.0",
			UserAgentInfo{"OS X", "", "Firefox", "125.0", DeviceTypeDesktop},
		},
		{
			"iPad",
			"Mozilla/5.0 (iPad; CPU OS 17_4_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4.1 Mobile/15E148 Safari/604.1",
			UserAgentInfo{"iOS", "17.4.1", "Safari", "17.4.1", DeviceTypeTablet},
		},
		{
			"Nexus 9",
			"Mozilla/5.0 (Linux; Android 11; Nexus 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Mobile Safari/537.36",
			UserAgentInfo{"Android", "11", "Chrome", "116", DeviceTypeTablet},
		},
		{"Googlebot Image", "Googlebot-Image/1.0", UserAgentInfo{"", "", "Googlebot Image", "1.0", DeviceTypeRobot}},
		{
			"Googlebot",
			"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; Googlebot/2.1; +http://www.google.com/bot.html) Chrome/W.X.Y.Z Safari/537.36",
			UserAgentInfo{"", "", "Googlebot", "2.1", DeviceTypeRobot},
		},
		{"UC Browser", "Mozilla/4.0 (compatible; MSIE 6.0; ) Opera/UCWEB7.0.2.37/28/999", UserAgentInfo{"", "", "UC Browser", "7.0", DeviceTypeMobile}},
		{"invalid", "INVALID", UserAgentInfo{}},
		{"empty", "", UserAgentInfo{}},
		{"over cap", strings.Repeat("x", 1024) + "Googlebot/2.1", UserAgentInfo{}},
	}
	driver := DefaultUserAgentDriver{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := driver.Parse(tc.agent)
			if got != tc.info {
				t.Fatalf("Parse = %+v, want %+v", got, tc.info)
			}
			for device, enabled := range map[string]bool{
				DeviceTypeDesktop: got.IsDesktop(), DeviceTypeMobile: got.IsMobile(),
				DeviceTypeTablet: got.IsTablet(), DeviceTypeRobot: got.IsRobot(),
			} {
				if enabled != (device == tc.info.DeviceType) {
					t.Errorf("device %q: got %v for %+v", device, enabled, got)
				}
			}
		})
	}
}
