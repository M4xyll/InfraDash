package views

import (
	"encoding/json"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
)

// Overview is the response of GET /overview (docs/api.md §9), polled by the
// dashboard and TV screens.
type Overview struct {
	GeneratedAt  time.Time         `json:"generated_at"`
	InstanceName string            `json:"instance_name"`
	Assets       OverviewAssets    `json:"assets"`
	Problems     []OverviewProblem `json:"problems"`
	Agents       OverviewAgents    `json:"agents"`
	Monitors     OverviewMonitors  `json:"monitors"`
	Bandwidth    OverviewBandwidth `json:"bandwidth"`
	IPAM         OverviewIPAM      `json:"ipam"`
	Storage      OverviewStorage   `json:"storage"`
	Backup       OverviewBackup    `json:"backup"`
	DDoS         OverviewDDoS      `json:"ddos"`
	RecentEvents []StatusEvent     `json:"recent_events"`
}

// OverviewAssets counts assets; every kind and status key is always present.
type OverviewAssets struct {
	Total    int            `json:"total"`
	ByKind   map[string]int `json:"by_kind"`
	ByStatus map[string]int `json:"by_status"`
}

// OverviewProblem is an asset that is down or degraded.
type OverviewProblem struct {
	ID              string     `json:"id"`
	Kind            string     `json:"kind"`
	Name            string     `json:"name"`
	Status          string     `json:"status"`
	StatusReason    string     `json:"status_reason"`
	StatusChangedAt *time.Time `json:"status_changed_at"`
	ParentName      *string    `json:"parent_name"`
	LocationName    *string    `json:"location_name"`
}

type OverviewAgents struct {
	Total   int `json:"total"`
	Online  int `json:"online"`
	Offline int `json:"offline"`
}

type OverviewMonitors struct {
	Total int `json:"total"`
	Up    int `json:"up"`
	Down  int `json:"down"`
}

type OverviewBandwidth struct {
	RxBps        int64               `json:"rx_bps"`
	TxBps        int64               `json:"tx_bps"`
	CapacityMbps int64               `json:"capacity_mbps"`
	UsagePct     float64             `json:"usage_pct"`
	Top          []BandwidthConsumer `json:"top"`
}

// BandwidthConsumer is one of the top live consumers.
type BandwidthConsumer struct {
	Asset apitypes.AssetRef `json:"asset"`
	RxBps int64             `json:"rx_bps"`
	TxBps int64             `json:"tx_bps"`
}

// OverviewIPAM aggregates IPv4 space; sizes are decimal strings like
// SubnetUsage (IPv6-safe contract even though only IPv4 is summed here).
type OverviewIPAM struct {
	V4Size         string  `json:"v4_size"`
	V4Used         int64   `json:"v4_used"`
	V4Free         string  `json:"v4_free"`
	UtilizationPct float64 `json:"utilization_pct"`
	Subnets        int     `json:"subnets"`
}

type OverviewStorage struct {
	TotalBytes     int64   `json:"total_bytes"`
	UsedBytes      int64   `json:"used_bytes"`
	AllocatedBytes int64   `json:"allocated_bytes"`
	UsagePct       float64 `json:"usage_pct"`
}

type OverviewBackup struct {
	TotalBytes int64   `json:"total_bytes"`
	UsedBytes  int64   `json:"used_bytes"`
	UsagePct   float64 `json:"usage_pct"`
	Targets    int     `json:"targets"`
	FailedJobs int     `json:"failed_jobs"`
}

type OverviewDDoS struct {
	Active       int         `json:"active"`
	Last24h      int         `json:"last_24h"`
	ActiveEvents []DDoSEvent `json:"active_events"`
}

// DDoSEvent mirrors the integrations module's DDoSEvent (docs/api.md §8).
type DDoSEvent struct {
	ID              string             `json:"id"`
	Integration     DDoSIntegrationRef `json:"integration"`
	ExternalID      string             `json:"external_id"`
	IP              string             `json:"ip"`
	Asset           *apitypes.AssetRef `json:"asset"`
	Status          string             `json:"status"`
	Vector          string             `json:"vector"`
	PeakBps         *int64             `json:"peak_bps"`
	PeakPps         *int64             `json:"peak_pps"`
	StartedAt       time.Time          `json:"started_at"`
	EndedAt         *time.Time         `json:"ended_at"`
	DurationSeconds int64              `json:"duration_seconds"`
	Details         json.RawMessage    `json:"details"`
}

// DDoSIntegrationRef identifies the provider of a DDoS event.
type DDoSIntegrationRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// StatusEvent mirrors the monitoring module's StatusEvent (docs/api.md §7).
type StatusEvent struct {
	ID         int64              `json:"id"`
	Asset      *apitypes.AssetRef `json:"asset"`
	Monitor    *apitypes.NamedRef `json:"monitor"`
	FromStatus string             `json:"from_status"`
	ToStatus   string             `json:"to_status"`
	Reason     string             `json:"reason"`
	OccurredAt time.Time          `json:"occurred_at"`
}

// Overview limits.
const (
	overviewMaxProblems     = 50
	overviewTopConsumers    = 5
	overviewRecentEvents    = 10
	overviewMaxActiveAttack = 50
)

var (
	assetKinds    = []string{"server", "vm", "container"}
	assetStatuses = []string{"up", "down", "degraded", "unknown", "maintenance", "monitoring_off"}
)
