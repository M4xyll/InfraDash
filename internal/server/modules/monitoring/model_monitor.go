package monitoring

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// Monitor types, statuses and HTTP methods (monitors CHECK constraints).
const (
	typeICMP = "icmp"
	typeTCP  = "tcp"
	typeHTTP = "http"

	statusUp      = "up"
	statusDown    = "down"
	statusUnknown = "unknown"
	statusPaused  = "paused"
)

var (
	monitorTypes    = []string{typeICMP, typeTCP, typeHTTP}
	monitorStatuses = []string{statusUp, statusDown, statusUnknown, statusPaused}
	httpMethods     = []string{"GET", "HEAD", "POST"}
)

// Defaults and bounds (schema 00006_monitoring.sql).
const (
	defaultInterval       = 30
	minInterval           = 10
	maxInterval           = 86400
	defaultTimeoutMS      = 5000
	minTimeoutMS          = 100
	maxTimeoutMS          = 60000
	defaultThreshold      = 3
	minThreshold          = 1
	maxThreshold          = 20
	defaultHTTPMethod     = "GET"
	defaultExpectedStatus = "200-399"
	maxNameLen            = 128
	maxKeywordLen         = 256
)

// Monitor is the API shape of a monitor (docs/api.md §7).
type Monitor struct {
	ID                  string             `json:"id"`
	Asset               *apitypes.AssetRef `json:"asset"`
	Name                string             `json:"name"`
	Type                string             `json:"type"`
	Target              string             `json:"target"`
	Port                *int               `json:"port"`
	IntervalSeconds     int                `json:"interval_seconds"`
	TimeoutMS           int                `json:"timeout_ms"`
	FailureThreshold    int                `json:"failure_threshold"`
	HTTPMethod          string             `json:"http_method"`
	ExpectedStatus      string             `json:"expected_status"`
	HTTPKeyword         string             `json:"http_keyword"`
	VerifyTLS           bool               `json:"verify_tls"`
	Enabled             bool               `json:"enabled"`
	Status              string             `json:"status"`
	ConsecutiveFailures int                `json:"consecutive_failures"`
	LastCheckedAt       *time.Time         `json:"last_checked_at"`
	LastLatencyMS       *float64           `json:"last_latency_ms"`
	LastError           string             `json:"last_error"`
	StatusChangedAt     *time.Time         `json:"status_changed_at"`
	Uptime24h           *float64           `json:"uptime_24h"`
	Uptime7d            *float64           `json:"uptime_7d"`
	CreatedAt           time.Time          `json:"created_at"`
	UpdatedAt           time.Time          `json:"updated_at"`
}

// monitorConfig holds the editable fields of a monitor: the common ground
// of create (defaults + request) and update (stored row + patch).
type monitorConfig struct {
	AssetID          *string
	Name             string
	Type             string
	Target           string
	Port             *int
	IntervalSeconds  int
	TimeoutMS        int
	FailureThreshold int
	HTTPMethod       string
	ExpectedStatus   string
	HTTPKeyword      string
	VerifyTLS        bool
	Enabled          bool
}

// configOf extracts the editable fields of a stored monitor.
func configOf(m *Monitor) monitorConfig {
	c := monitorConfig{
		Name: m.Name, Type: m.Type, Target: m.Target, Port: m.Port,
		IntervalSeconds: m.IntervalSeconds, TimeoutMS: m.TimeoutMS, FailureThreshold: m.FailureThreshold,
		HTTPMethod: m.HTTPMethod, ExpectedStatus: m.ExpectedStatus, HTTPKeyword: m.HTTPKeyword,
		VerifyTLS: m.VerifyTLS, Enabled: m.Enabled,
	}
	if m.Asset != nil {
		id := m.Asset.ID
		c.AssetID = &id
	}
	return c
}

// createMonitorRequest is the body of POST /monitors.
type createMonitorRequest struct {
	AssetID          *string `json:"asset_id"`
	Name             string  `json:"name"`
	Type             string  `json:"type"`
	Target           string  `json:"target"`
	Port             *int    `json:"port"`
	IntervalSeconds  *int    `json:"interval_seconds"`
	TimeoutMS        *int    `json:"timeout_ms"`
	FailureThreshold *int    `json:"failure_threshold"`
	HTTPMethod       *string `json:"http_method"`
	ExpectedStatus   *string `json:"expected_status"`
	HTTPKeyword      *string `json:"http_keyword"`
	VerifyTLS        *bool   `json:"verify_tls"`
	Enabled          *bool   `json:"enabled"`
}

// toConfig applies the request over the defaults.
func (in *createMonitorRequest) toConfig() monitorConfig {
	c := monitorConfig{
		AssetID: in.AssetID, Name: in.Name, Type: in.Type, Target: in.Target, Port: in.Port,
		IntervalSeconds: defaultInterval, TimeoutMS: defaultTimeoutMS, FailureThreshold: defaultThreshold,
		HTTPMethod: defaultHTTPMethod, ExpectedStatus: defaultExpectedStatus, VerifyTLS: true, Enabled: true,
	}
	setIf(&c.IntervalSeconds, in.IntervalSeconds)
	setIf(&c.TimeoutMS, in.TimeoutMS)
	setIf(&c.FailureThreshold, in.FailureThreshold)
	setIf(&c.HTTPMethod, in.HTTPMethod)
	setIf(&c.ExpectedStatus, in.ExpectedStatus)
	setIf(&c.HTTPKeyword, in.HTTPKeyword)
	setIf(&c.VerifyTLS, in.VerifyTLS)
	setIf(&c.Enabled, in.Enabled)
	return c
}

// updateMonitorRequest is the body of PATCH /monitors/{id}. Absent (or null)
// pointer fields are unchanged; asset_id and port distinguish an explicit null
// (detach / clear) from absence.
type updateMonitorRequest struct {
	AssetID          nullable[string] `json:"asset_id"`
	Name             *string          `json:"name"`
	Type             *string          `json:"type"`
	Target           *string          `json:"target"`
	Port             nullable[int]    `json:"port"`
	IntervalSeconds  *int             `json:"interval_seconds"`
	TimeoutMS        *int             `json:"timeout_ms"`
	FailureThreshold *int             `json:"failure_threshold"`
	HTTPMethod       *string          `json:"http_method"`
	ExpectedStatus   *string          `json:"expected_status"`
	HTTPKeyword      *string          `json:"http_keyword"`
	VerifyTLS        *bool            `json:"verify_tls"`
	Enabled          *bool            `json:"enabled"`
}

// apply merges the patch into c and returns the names of provided fields.
func (in *updateMonitorRequest) apply(c *monitorConfig) []string {
	var changed []string
	track := func(name string, set bool) {
		if set {
			changed = append(changed, name)
		}
	}
	if in.AssetID.Set {
		c.AssetID = in.AssetID.Ptr()
	}
	track("asset_id", in.AssetID.Set)
	track("name", setIf(&c.Name, in.Name))
	track("type", setIf(&c.Type, in.Type))
	track("target", setIf(&c.Target, in.Target))
	if in.Port.Set {
		c.Port = in.Port.Ptr()
	}
	track("port", in.Port.Set)
	track("interval_seconds", setIf(&c.IntervalSeconds, in.IntervalSeconds))
	track("timeout_ms", setIf(&c.TimeoutMS, in.TimeoutMS))
	track("failure_threshold", setIf(&c.FailureThreshold, in.FailureThreshold))
	track("http_method", setIf(&c.HTTPMethod, in.HTTPMethod))
	track("expected_status", setIf(&c.ExpectedStatus, in.ExpectedStatus))
	track("http_keyword", setIf(&c.HTTPKeyword, in.HTTPKeyword))
	track("verify_tls", setIf(&c.VerifyTLS, in.VerifyTLS))
	track("enabled", setIf(&c.Enabled, in.Enabled))
	return changed
}

// setIf copies *src into dst when src is not nil and reports whether it did.
func setIf[T any](dst *T, src *T) bool {
	if src == nil {
		return false
	}
	*dst = *src
	return true
}

// monitorFilter holds the GET /monitors query.
type monitorFilter struct {
	AssetID string
	Status  string
	Type    string
	Q       string
}
