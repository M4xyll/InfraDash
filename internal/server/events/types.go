package events

import "time"

// Event types. Realtime topic mapping: see TopicOf.
const (
	// topic "status"
	AssetStatusChanged     = "asset.status_changed"
	MonitorStatusChanged   = "monitor.status_changed"
	AgentConnectionChanged = "agent.connection_changed"
	// topic "inventory"
	AssetCreated = "asset.created"
	AssetUpdated = "asset.updated"
	AssetDeleted = "asset.deleted"
	// topic "metrics"
	MetricsLive    = "metrics.live"
	BandwidthTotal = "bandwidth.total"
	// topic "ddos" (Data = ddos.DDoSEvent, the DDoSEvent API struct of docs/api.md §8)
	DDoSEventStarted = "ddos.event_started"
	DDoSEventUpdated = "ddos.event_updated"
	DDoSEventEnded   = "ddos.event_ended"
	// topic "energy" (Data = EnergyReadingData)
	EnergyReading = "energy.reading"
	// internal only (notifications), not forwarded to WebSocket clients
	StorageThreshold = "storage.threshold"
	BackupFailed     = "backup.failed"
)

// Realtime topics.
const (
	TopicStatus    = "status"
	TopicInventory = "inventory"
	TopicMetrics   = "metrics"
	TopicDDoS      = "ddos"
	TopicEnergy    = "energy"
)

// TopicOf maps an event type to its realtime topic ("" = not forwarded).
func TopicOf(eventType string) string {
	switch eventType {
	case AssetStatusChanged, MonitorStatusChanged, AgentConnectionChanged:
		return TopicStatus
	case AssetCreated, AssetUpdated, AssetDeleted:
		return TopicInventory
	case MetricsLive, BandwidthTotal:
		return TopicMetrics
	case DDoSEventStarted, DDoSEventUpdated, DDoSEventEnded:
		return TopicDDoS
	case EnergyReading:
		return TopicEnergy
	default:
		return ""
	}
}

// TopicPermissions lists the permissions granting access to a topic (any of).
var TopicPermissions = map[string][]string{
	TopicStatus:    {"assets:read", "overview:read"},
	TopicInventory: {"assets:read"},
	TopicMetrics:   {"metrics:read", "overview:read"},
	TopicDDoS:      {"ddos:read", "overview:read"},
	TopicEnergy:    {"energy:read"},
}

// --- payloads (JSON shapes are part of the API contract, docs/api.md §2) ----

type AssetStatusChangedData struct {
	AssetID string `json:"asset_id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	From    string `json:"from"`
	To      string `json:"to"`
	Reason  string `json:"reason"`
}

type MonitorStatusChangedData struct {
	MonitorID string  `json:"monitor_id"`
	AssetID   *string `json:"asset_id"`
	Name      string  `json:"name"`
	From      string  `json:"from"`
	To        string  `json:"to"`
	Error     string  `json:"error"`
}

type AgentConnectionChangedData struct {
	AgentID string `json:"agent_id"`
	AssetID string `json:"asset_id"`
	Online  bool   `json:"online"`
}

type InventoryChangedData struct {
	AssetID string `json:"asset_id"`
	Kind    string `json:"kind"`
}

// LiveMetrics is the latest sample of an asset (also used by the live cache).
type LiveMetrics struct {
	AssetID   string    `json:"asset_id"`
	TS        time.Time `json:"ts"`
	CPUPct    *float64  `json:"cpu_pct"`
	MemUsed   *int64    `json:"mem_used"`
	MemTotal  *int64    `json:"mem_total"`
	DiskUsed  *int64    `json:"disk_used"`
	DiskTotal *int64    `json:"disk_total"`
	NetRxBps  *int64    `json:"net_rx_bps"`
	NetTxBps  *int64    `json:"net_tx_bps"`
	Load1     *float64  `json:"load1"`
}

// EnergyReadingData is one power reading of a server (energy module).
type EnergyReadingData struct {
	AssetID string    `json:"asset_id"`
	TS      time.Time `json:"ts"`
	Watts   float64   `json:"watts"`
}

type BandwidthTotalData struct {
	TS           time.Time `json:"ts"`
	RxBps        int64     `json:"rx_bps"`
	TxBps        int64     `json:"tx_bps"`
	CapacityMbps int64     `json:"capacity_mbps"`
	UsagePct     float64   `json:"usage_pct"`
}

type StorageThresholdData struct {
	PoolID   string  `json:"pool_id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"` // "pool" | "backup_target"
	UsagePct float64 `json:"usage_pct"`
}

type BackupFailedData struct {
	JobID      string `json:"job_id"`
	Name       string `json:"name"`
	TargetName string `json:"target_name"`
	AssetName  string `json:"asset_name"`
	Message    string `json:"message"`
}
