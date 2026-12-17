package monitoring

import (
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/events"
)

// MonitorResult is one check result (or one downsampled bucket).
type MonitorResult struct {
	TS        time.Time `json:"ts"`
	OK        bool      `json:"ok"`
	LatencyMS *float64  `json:"latency_ms"`
	Error     string    `json:"error"`
}

// ResultsResponse is GET /monitors/{id}/results.
type ResultsResponse struct {
	Points       []MonitorResult `json:"points"`
	UptimePct    *float64        `json:"uptime_pct"`
	AvgLatencyMS *float64        `json:"avg_latency_ms"`
}

// StatusEvent is one status transition of an asset or a monitor.
type StatusEvent struct {
	ID         int64              `json:"id"`
	Asset      *apitypes.AssetRef `json:"asset"`
	Monitor    *apitypes.NamedRef `json:"monitor"`
	FromStatus string             `json:"from_status"`
	ToStatus   string             `json:"to_status"`
	Reason     string             `json:"reason"`
	OccurredAt time.Time          `json:"occurred_at"`
}

// statusEventFilter holds the GET /status/events query.
type statusEventFilter struct {
	AssetID   string
	MonitorID string
	From      *time.Time
	To        *time.Time
}

// StatusSummary is GET /status/summary. Count maps always contain every
// status key plus "total".
type StatusSummary struct {
	Assets   map[string]int `json:"assets"`
	Monitors map[string]int `json:"monitors"`
	Agents   AgentCounts    `json:"agents"`
	Problems []ProblemAsset `json:"problems"`
}

// AgentCounts summarises active (non-revoked) agents.
type AgentCounts struct {
	Total   int `json:"total"`
	Online  int `json:"online"`
	Offline int `json:"offline"`
}

// ProblemAsset is an asset down or degraded, with how long it has been so.
type ProblemAsset struct {
	Asset
	DurationSeconds int64 `json:"duration_seconds"`
}

// Asset mirrors the Asset shape of docs/api.md §3. It is read here (modules
// may read any table) because the status summary embeds full assets.
type Asset struct {
	ID                    string               `json:"id"`
	Kind                  string               `json:"kind"`
	Subtype               string               `json:"subtype"`
	ParentID              *string              `json:"parent_id"`
	LocationID            *string              `json:"location_id"`
	Name                  string               `json:"name"`
	Hostname              string               `json:"hostname"`
	Description           string               `json:"description"`
	Tags                  []string             `json:"tags"`
	Provider              string               `json:"provider"`
	OS                    string               `json:"os"`
	CPUModel              string               `json:"cpu_model"`
	CPUCores              *int64               `json:"cpu_cores"`
	MemoryBytes           *int64               `json:"memory_bytes"`
	DiskBytes             *int64               `json:"disk_bytes"`
	BandwidthCapacityMbps *int64               `json:"bandwidth_capacity_mbps"`
	Hypervisor            string               `json:"hypervisor"`
	Image                 string               `json:"image"`
	Source                string               `json:"source"`
	ExternalRef           *string              `json:"external_ref"`
	DiscoveredState       string               `json:"discovered_state"`
	Status                string               `json:"status"`
	StatusReason          string               `json:"status_reason"`
	StatusChangedAt       *time.Time           `json:"status_changed_at"`
	Maintenance           bool                 `json:"maintenance"`
	Monitoring            bool                 `json:"monitoring"`
	MonthlyCostCents      *int64               `json:"monthly_cost_cents"`
	Currency              string               `json:"currency"`
	ManagementURL         string               `json:"management_url"`
	Attributes            map[string]string    `json:"attributes"`
	PrimaryIP             *string              `json:"primary_ip"`
	Agent                 *apitypes.AgentBrief `json:"agent"`
	Parent                *apitypes.AssetRef   `json:"parent"`
	Location              *apitypes.NamedRef   `json:"location"`
	ChildrenCount         int                  `json:"children_count"`
	Live                  *events.LiveMetrics  `json:"live"`
	CreatedAt             time.Time            `json:"created_at"`
	UpdatedAt             time.Time            `json:"updated_at"`
}

// Asset statuses (assets CHECK constraint).
const (
	assetUp          = "up"
	assetDown        = "down"
	assetDegraded    = "degraded"
	assetUnknown     = "unknown"
	assetMaintenance = "maintenance"
	// assetMonitoringOff: the user disabled the monitoring of the asset
	// (assets.monitoring = false): it never raises up/down alerts.
	assetMonitoringOff = "monitoring_off"
)

var assetStatuses = []string{assetUp, assetDown, assetDegraded, assetUnknown, assetMaintenance, assetMonitoringOff}
