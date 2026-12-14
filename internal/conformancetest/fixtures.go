// Package conformancetest decodes shared PHP fixtures for the core and adapter tests.
package conformancetest

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url"
)

func Load[T any](t *testing.T, root, filename string) T {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "testdata", "conformance", filename))
	if err != nil {
		t.Fatal(err)
	}
	var fixture T
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fixture); err != nil {
		t.Fatalf("decode %s: %v", filename, err)
	}
	return fixture
}

func AssertJSON(t *testing.T, got any, want json.RawMessage) {
	t.Helper()
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var actual, expected any
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("got %s, want %s", data, bytes.TrimSpace(want))
	}
}

type Defaults struct {
	Cases []struct {
		ID       string          `json:"id"`
		Key      string          `json:"key"`
		Expected json.RawMessage `json:"expected"`
	} `json:"cases"`
}

type Redirects struct {
	FrozenNow           time.Time         `json:"frozen_now"`
	DeviceTypeConstants map[string]string `json:"device_type_constants"`
	RedirectCases       []RedirectCase    `json:"redirect_cases"`
	UserAgentCases      []UserAgentCase   `json:"user_agent_cases"`
}

type RedirectCase struct {
	ID    string `json:"id"`
	Input struct {
		ID            string  `json:"id"`
		ShortURL      *Link   `json:"short_url"`
		RepeatRequest bool    `json:"repeat_request"`
		Request       Request `json:"request"`
	} `json:"input"`
	Responses []struct {
		Status   int     `json:"status"`
		Location *string `json:"location"`
	} `json:"responses"`
	VisitCount       int64   `json:"visit_count"`
	Visits           []Visit `json:"visits"`
	EventsDispatched int     `json:"events_dispatched"`
}

func (c RedirectCase) RequestCount() int {
	if c.Input.RepeatRequest {
		return 2
	}
	return 1
}

type Request struct {
	Path      string `json:"path"`
	IP        string `json:"ip"`
	Referer   string `json:"referer"`
	UserAgent string `json:"user_agent"`
}

type Link struct {
	DestinationURL     string     `json:"destination_url"`
	URLKey             string     `json:"url_key"`
	SingleUse          bool       `json:"single_use"`
	ForwardQueryParams bool       `json:"forward_query_params"`
	RedirectStatusCode *int       `json:"redirect_status_code"`
	ActivatedAt        time.Time  `json:"activated_at"`
	DeactivatedAt      *time.Time `json:"deactivated_at"`
	TrackingOptions
}

type TrackingOptions struct {
	TrackVisits                 *bool `json:"track_visits"`
	TrackIPAddress              *bool `json:"track_ip_address"`
	TrackOperatingSystem        *bool `json:"track_operating_system"`
	TrackOperatingSystemVersion *bool `json:"track_operating_system_version"`
	TrackBrowser                *bool `json:"track_browser"`
	TrackBrowserVersion         *bool `json:"track_browser_version"`
	TrackRefererURL             *bool `json:"track_referer_url"`
	TrackDeviceType             *bool `json:"track_device_type"`
}

// Record converts the PHP fixture's seeded database row. Activation may be in the past.
func (l Link) Record() *shorturl.ShortURL {
	// The PHP oracle seeds these rows with tracking and every field on by default.
	return &shorturl.ShortURL{
		DestinationURL: l.DestinationURL, URLKey: l.URLKey, SingleUse: l.SingleUse,
		ForwardQueryParams: l.ForwardQueryParams, ActivatedAt: l.ActivatedAt, DeactivatedAt: l.DeactivatedAt,
		RedirectStatusCode:          Or(l.RedirectStatusCode, 301),
		TrackVisits:                 Or(l.TrackVisits, true),
		TrackIPAddress:              Or(l.TrackIPAddress, true),
		TrackOperatingSystem:        Or(l.TrackOperatingSystem, true),
		TrackOperatingSystemVersion: Or(l.TrackOperatingSystemVersion, true),
		TrackBrowser:                Or(l.TrackBrowser, true),
		TrackBrowserVersion:         Or(l.TrackBrowserVersion, true),
		TrackRefererURL:             Or(l.TrackRefererURL, true),
		TrackDeviceType:             Or(l.TrackDeviceType, true),
	}
}

func Or[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}

type Metadata struct {
	OperatingSystem        *string `json:"operating_system"`
	OperatingSystemVersion *string `json:"operating_system_version"`
	Browser                *string `json:"browser"`
	BrowserVersion         *string `json:"browser_version"`
	DeviceType             *string `json:"device_type"`
}

type UserAgentCase struct {
	ID        string  `json:"id"`
	UserAgent *string `json:"user_agent"`
	Metadata
}

type Visit struct {
	IPAddress  *string   `json:"ip_address"`
	RefererURL *string   `json:"referer_url"`
	VisitedAt  time.Time `json:"visited_at"`
	Metadata
}

func (v Visit) Assert(t *testing.T, got shorturl.ShortURLVisit) {
	t.Helper()
	for _, column := range []struct {
		name      string
		got, want *string
	}{
		{"ip_address", got.IPAddress, v.IPAddress},
		{"referer_url", got.RefererURL, v.RefererURL},
		{"operating_system", got.OperatingSystem, v.OperatingSystem},
		{"operating_system_version", got.OperatingSystemVersion, v.OperatingSystemVersion},
		{"browser", got.Browser, v.Browser},
		{"browser_version", got.BrowserVersion, v.BrowserVersion},
		{"device_type", got.DeviceType, v.DeviceType},
	} {
		if !reflect.DeepEqual(column.got, column.want) {
			t.Errorf("%s = %q, want %q (empty possible for NULL)", column.name, Or(column.got, "<NULL>"), Or(column.want, "<NULL>"))
		}
	}
	if !got.VisitedAt.Equal(v.VisitedAt) {
		t.Errorf("visited_at = %s, want %s", got.VisitedAt, v.VisitedAt)
	}
}
