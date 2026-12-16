package ddos

import (
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
)

// IntegrationRef is the {id, name, type} reference embedded in DDoSEvent.
type IntegrationRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// DDoSEvent is the API shape of an attack (docs/api.md §8). It is also the
// Data of the ddos.event_* bus events.
type DDoSEvent struct {
	ID              string             `json:"id"`
	Integration     IntegrationRef     `json:"integration"`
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
	Details         map[string]any     `json:"details"`
}

// ProtectedIP is an address or block covered by an anti-DDoS provider.
type ProtectedIP struct {
	Integration apitypes.NamedRef  `json:"integration"`
	IP          string             `json:"ip"`
	Asset       *apitypes.AssetRef `json:"asset"`
	Mitigation  string             `json:"mitigation"`
	UnderAttack bool               `json:"under_attack"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

// ProviderBrief is one configured anti-DDoS integration in the summary.
type ProviderBrief struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	Status     string     `json:"status"`
	LastSyncAt *time.Time `json:"last_sync_at"`
	// Seconds between two provider syncs: the fastest the provider data can
	// change, so clients never poll the DDoS views faster than this.
	SyncIntervalSeconds int `json:"sync_interval_seconds"`
}

// TimelineDay aggregates the attacks started on one UTC day.
type TimelineDay struct {
	Day     string `json:"day"` // YYYY-MM-DD
	Attacks int    `json:"attacks"`
	PeakBps *int64 `json:"peak_bps"`
}

// Summary is the response of GET /ddos/summary.
type Summary struct {
	ActiveAttacks  int             `json:"active_attacks"`
	Attacks24h     int             `json:"attacks_24h"`
	Attacks30d     int             `json:"attacks_30d"`
	ProtectedIPs   int             `json:"protected_ips"`
	IPsUnderAttack int             `json:"ips_under_attack"`
	MaxPeakBps30d  *int64          `json:"max_peak_bps_30d"`
	LastAttack     *DDoSEvent      `json:"last_attack"`
	Providers      []ProviderBrief `json:"providers"`
	Timeline       []TimelineDay   `json:"timeline"`
}

// Event statuses (ddos_events.status).
const (
	StatusActive = "active"
	StatusEnded  = "ended"
)

// Mitigation modes (ddos_protected_ips.mitigation).
const (
	MitigationAuto      = "auto"
	MitigationPermanent = "permanent"
	MitigationOff       = "off"
	MitigationUnknown   = "unknown"
)

// durationSeconds is the elapsed time of an attack: until ended_at, or until
// now while it is still active. Never negative (clock skew).
func durationSeconds(startedAt time.Time, endedAt *time.Time, now time.Time) int64 {
	end := now
	if endedAt != nil {
		end = *endedAt
	}
	d := int64(end.Sub(startedAt) / time.Second)
	if d < 0 {
		return 0
	}
	return d
}
