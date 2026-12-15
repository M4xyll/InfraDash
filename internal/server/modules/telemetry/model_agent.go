package telemetry

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// Agent is the API shape of an agent (docs/api.md §6).
type Agent struct {
	ID                    string            `json:"id"`
	Asset                 apitypes.AssetRef `json:"asset"`
	Status                string            `json:"status"`
	Online                bool              `json:"online"`
	Version               string            `json:"version"`
	ProtocolVersion       int               `json:"protocol_version"`
	OS                    string            `json:"os"`
	Arch                  string            `json:"arch"`
	Hostname              string            `json:"hostname"`
	Capabilities          []string          `json:"capabilities"`
	ReportIntervalSeconds int               `json:"report_interval_seconds"`
	CollectDocker         bool              `json:"collect_docker"`
	CollectProxmox        bool              `json:"collect_proxmox"`
	LastSeenAt            *time.Time        `json:"last_seen_at"`
	LastIP                *string           `json:"last_ip"`
	LastInventoryAt       *time.Time        `json:"last_inventory_at"`
	CreatedAt             time.Time         `json:"created_at"`
	UpdatedAt             time.Time         `json:"updated_at"`
}

// Agent statuses.
const (
	agentActive  = "active"
	agentRevoked = "revoked"
)

// Bounds of agents.report_interval_seconds (schema CHECK).
const (
	minReportInterval = 5
	maxReportInterval = 3600
)

// updateAgentRequest is the body of PATCH /agents/{id} (nil = unchanged).
type updateAgentRequest struct {
	ReportIntervalSeconds *int  `json:"report_interval_seconds"`
	CollectDocker         *bool `json:"collect_docker"`
	CollectProxmox        *bool `json:"collect_proxmox"`
}

// agentFilter holds the GET /agents query parameters.
type agentFilter struct {
	Status string
	Online *bool
	Q      string
}
