// Provenance: ported from the ShortURL and ShortURLVisit models and migrations in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import "time"

// ShortURL represents PHP's Models\ShortURL, including the fields used at redirect time.
type ShortURL struct {
	// ID is PHP's id column.
	ID int64
	// DestinationURL is PHP's destination_url column.
	DestinationURL string
	// DefaultShortURL is PHP's default_short_url column.
	DefaultShortURL string
	// URLKey is PHP's url_key column and contains an encoded route segment.
	URLKey string
	// SingleUse is PHP's single_use column.
	SingleUse bool
	// ForwardQueryParams is PHP's forward_query_params column.
	ForwardQueryParams bool
	// TrackVisits is PHP's track_visits column.
	TrackVisits bool
	// RedirectStatusCode is PHP's redirect_status_code column.
	RedirectStatusCode int
	// TrackIPAddress is PHP's track_ip_address column.
	TrackIPAddress bool
	// TrackOperatingSystem is PHP's track_operating_system column.
	TrackOperatingSystem bool
	// TrackOperatingSystemVersion is PHP's track_operating_system_version column.
	TrackOperatingSystemVersion bool
	// TrackBrowser is PHP's track_browser column.
	TrackBrowser bool
	// TrackBrowserVersion is PHP's track_browser_version column.
	TrackBrowserVersion bool
	// TrackRefererURL is PHP's track_referer_url column.
	TrackRefererURL bool
	// TrackDeviceType is PHP's track_device_type column.
	TrackDeviceType bool
	// ActivatedAt is PHP's activated_at column. Zero represents no activation limit.
	ActivatedAt time.Time
	// DeactivatedAt is PHP's deactivated_at column. Nil represents no expiration.
	DeactivatedAt *time.Time
	// CreatedAt is PHP's created_at column.
	CreatedAt time.Time
	// UpdatedAt is PHP's updated_at column.
	UpdatedAt time.Time
}

// TrackingEnabled reports whether to collect metadata, as in PHP's ShortURL::trackingEnabled.
func (s ShortURL) TrackingEnabled() bool {
	return s.TrackVisits
}

// TrackingFields lists the enabled field switches, as in PHP's ShortURL::trackingFields.
func (s ShortURL) TrackingFields() []string {
	fields := make([]string, 0, 7)
	for _, field := range []struct {
		name    string
		enabled bool
	}{
		{"ip_address", s.TrackIPAddress},
		{"operating_system", s.TrackOperatingSystem},
		{"operating_system_version", s.TrackOperatingSystemVersion},
		{"browser", s.TrackBrowser},
		{"browser_version", s.TrackBrowserVersion},
		{"referer_url", s.TrackRefererURL},
		{"device_type", s.TrackDeviceType},
	} {
		if field.enabled {
			fields = append(fields, field.name)
		}
	}
	return fields
}

// ShortURLVisit represents PHP's Models\ShortURLVisit. Nil metadata corresponds to SQL NULL.
type ShortURLVisit struct {
	// ID is PHP's id column.
	ID int64
	// ShortURLID is PHP's short_url_id foreign key.
	ShortURLID int64
	// IPAddress is PHP's nullable ip_address column.
	IPAddress *string
	// OperatingSystem is PHP's nullable operating_system column.
	OperatingSystem *string
	// OperatingSystemVersion is PHP's nullable operating_system_version column.
	OperatingSystemVersion *string
	// Browser is PHP's nullable browser column.
	Browser *string
	// BrowserVersion is PHP's nullable browser_version column.
	BrowserVersion *string
	// RefererURL is PHP's nullable referer_url column.
	RefererURL *string
	// DeviceType is PHP's nullable device_type column.
	DeviceType *string
	// VisitedAt is PHP's visited_at column.
	VisitedAt time.Time
	// CreatedAt is PHP's created_at column.
	CreatedAt time.Time
	// UpdatedAt is PHP's updated_at column.
	UpdatedAt time.Time
}

// ApplyTrackingPolicy clears metadata disabled by the visit tracking switches
// used by PHP's Resolver::handleVisit. For example, a link with TrackVisits
// disabled keeps the visit timestamps and clears its IP address and other metadata.
func ApplyTrackingPolicy(record ShortURL, visit *ShortURLVisit) {
	if visit == nil {
		return
	}
	for _, field := range []struct {
		enabled bool
		value   **string
	}{
		{record.TrackIPAddress, &visit.IPAddress},
		{record.TrackOperatingSystem, &visit.OperatingSystem},
		{record.TrackOperatingSystemVersion, &visit.OperatingSystemVersion},
		{record.TrackBrowser, &visit.Browser},
		{record.TrackBrowserVersion, &visit.BrowserVersion},
		{record.TrackRefererURL, &visit.RefererURL},
		{record.TrackDeviceType, &visit.DeviceType},
	} {
		if !record.TrackVisits || !field.enabled {
			*field.value = nil
		}
	}
}

const (
	// DeviceTypeDesktop is the desktop result from PHP's Resolver::guessDeviceType.
	DeviceTypeDesktop = "desktop"
	// DeviceTypeMobile is the mobile result from PHP's Resolver::guessDeviceType.
	DeviceTypeMobile = "mobile"
	// DeviceTypeTablet is the tablet result from PHP's Resolver::guessDeviceType.
	DeviceTypeTablet = "tablet"
	// DeviceTypeRobot is the robot result from PHP's Resolver::guessDeviceType.
	DeviceTypeRobot = "robot"
)
