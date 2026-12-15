package runner

import (
	"time"

	"github.com/infradash/infradash/internal/agent/collector"
	"github.com/infradash/infradash/pkg/protocol"
)

// AgentConfig bounds (pkg/protocol comments and the agents table CHECKs).
const (
	minReportSeconds    = 5
	maxReportSeconds    = 3600
	minInventorySeconds = 60
	maxInventorySeconds = 86400
)

// normalizeConfig clamps server-provided intervals to the documented ranges
// and replaces zero values by the defaults.
func normalizeConfig(c protocol.AgentConfig) protocol.AgentConfig {
	if c.ReportIntervalSeconds == 0 {
		c.ReportIntervalSeconds = protocol.DefaultReportSeconds
	}
	if c.InventoryIntervalSeconds == 0 {
		c.InventoryIntervalSeconds = protocol.DefaultInventorySecs
	}
	c.ReportIntervalSeconds = min(max(c.ReportIntervalSeconds, minReportSeconds), maxReportSeconds)
	c.InventoryIntervalSeconds = min(max(c.InventoryIntervalSeconds, minInventorySeconds), maxInventorySeconds)
	return c
}

// isEmptyConfig detects a response without a usable config (both intervals
// unset): applying it would silently disable every optional collector.
func isEmptyConfig(c protocol.AgentConfig) bool {
	return c.ReportIntervalSeconds == 0 && c.InventoryIntervalSeconds == 0
}

// toggles converts the server config into collector toggles. The collector
// itself never enables what the local config disabled.
func toggles(c protocol.AgentConfig) collector.Toggles {
	return collector.Toggles{Docker: c.CollectDocker, Proxmox: c.CollectProxmox}
}

func reportInterval(c protocol.AgentConfig) time.Duration {
	return time.Duration(c.ReportIntervalSeconds) * time.Second
}

func inventoryInterval(c protocol.AgentConfig) time.Duration {
	return time.Duration(c.InventoryIntervalSeconds) * time.Second
}
