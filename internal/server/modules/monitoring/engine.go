package monitoring

import (
	"fmt"
	"strings"
)

// assetSignals are the inputs of the status of one asset (architecture.md §5).
type assetSignals struct {
	// MonitoringDisabled: the user turned the monitoring of the asset off
	// (a disabled asset keeps its inventory and metrics but is evaluated
	// as "monitoring_off" and never raises up/down alerts).
	MonitoringDisabled bool
	Maintenance        bool
	// InWindow: an enabled maintenance window covers now (UTC).
	InWindow bool
	// HasAgent: an active (non-revoked) agent is attached.
	HasAgent    bool
	AgentOnline bool
	// AgentPending: the agent looks offline but the server itself has not
	// been running long enough to tell (it could not report while we were
	// down). Its verdict is deferred instead of flapping every asset to down
	// on each server restart.
	AgentPending bool
	// Monitor counts over enabled monitors attached to the asset.
	MonitorsEnabled int
	MonitorsUp      int
	MonitorsDown    int
	DiscoveredState string
}

// discoverySignals maps discovered states to a signal (others are ignored).
var discoverySignals = map[string]string{
	"running": assetUp,
	"stopped": assetDown,
	"exited":  assetDown,
	"missing": assetDown,
}

// discoveryReasons are the human labels of discovered states.
var discoveryReasons = map[string]string{
	"running": "running",
	"stopped": "stopped",
	"exited":  "exited",
	"missing": "no longer discovered",
}

// computeAssetStatus derives an asset's status and a human-readable reason
// from its signals. ok=false means the evaluation is deferred (pending
// agent) and the stored status must be kept.
//
// Rules: maintenance wins (manual mode or scheduled window); no signal →
// unknown; all up → up; all down → down; mixed → degraded. The discovery
// signal only counts for assets with neither an agent nor an enabled monitor.
func computeAssetStatus(s assetSignals) (status, reason string, ok bool) {
	if s.MonitoringDisabled {
		return assetMonitoringOff, "monitoring disabled", true
	}
	if s.Maintenance {
		return assetMaintenance, "maintenance mode", true
	}
	if s.InWindow {
		return assetMaintenance, "maintenance window", true
	}
	if s.HasAgent && s.AgentPending {
		return "", "", false
	}

	var up, down int
	var upParts, downParts []string
	if s.HasAgent {
		if s.AgentOnline {
			up++
			upParts = append(upParts, "agent online")
		} else {
			down++
			downParts = append(downParts, "agent offline")
		}
	}
	if n := s.MonitorsUp + s.MonitorsDown; n > 0 {
		up += s.MonitorsUp
		down += s.MonitorsDown
		if s.MonitorsDown > 0 {
			downParts = append(downParts, countLabel(s.MonitorsDown, n, "down"))
		} else {
			upParts = append(upParts, countLabel(s.MonitorsUp, n, "up"))
		}
	}
	if !s.HasAgent && s.MonitorsEnabled == 0 {
		switch discoverySignals[s.DiscoveredState] {
		case assetUp:
			up++
			upParts = append(upParts, discoveryReasons[s.DiscoveredState])
		case assetDown:
			down++
			downParts = append(downParts, discoveryReasons[s.DiscoveredState])
		}
	}

	switch {
	case up == 0 && down == 0:
		return assetUnknown, unknownReason(s), true
	case down == 0:
		return assetUp, strings.Join(upParts, ", "), true
	case up == 0:
		return assetDown, strings.Join(downParts, ", "), true
	default:
		return assetDegraded, strings.Join(downParts, ", "), true
	}
}

// countLabel renders "2/3 monitors down" or "monitor up".
func countLabel(k, n int, state string) string {
	if n == 1 {
		return "monitor " + state
	}
	return fmt.Sprintf("%d/%d monitors %s", k, n, state)
}

// unknownReason explains why no signal is available.
func unknownReason(s assetSignals) string {
	switch {
	case s.MonitorsEnabled > 0:
		return "waiting for monitor results"
	case s.DiscoveredState != "":
		return "discovered state: " + s.DiscoveredState
	default:
		return "no agent, monitor or discovery signal"
	}
}
