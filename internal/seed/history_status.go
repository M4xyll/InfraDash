package seed

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// agentOfflineAfter is when the server considers a silent agent offline
// (3 × the 10 s report interval + 5 s, db.AgentOnlineSQL).
const agentOfflineAfter = 35 * time.Second

// assetSignals mirrors the inputs of the server's status engine.
type assetSignals struct {
	hasAgent, agentOnline    bool
	monitorsUp, monitorsDown int
}

// assetStatus mirrors computeAssetStatus (internal/server/modules/
// monitoring/engine.go) for the signals the history varies: the agent and
// the monitors (assets with either ignore the discovery signal).
func assetStatus(s assetSignals) (string, string) {
	var up, down int
	var upParts, downParts []string
	if s.hasAgent {
		if s.agentOnline {
			up++
			upParts = append(upParts, "agent online")
		} else {
			down++
			downParts = append(downParts, "agent offline")
		}
	}
	if n := s.monitorsUp + s.monitorsDown; n > 0 {
		up, down = up+s.monitorsUp, down+s.monitorsDown
		if s.monitorsDown > 0 {
			downParts = append(downParts, countLabel(s.monitorsDown, n, "down"))
		} else {
			upParts = append(upParts, countLabel(s.monitorsUp, n, "up"))
		}
	}
	switch {
	case up == 0 && down == 0:
		return "unknown", ""
	case down == 0:
		return "up", strings.Join(upParts, ", ")
	case up == 0:
		return "down", strings.Join(downParts, ", ")
	default:
		return "degraded", strings.Join(downParts, ", ")
	}
}

func countLabel(k, n int, state string) string {
	if n == 1 {
		return "monitor " + state
	}
	return fmt.Sprintf("%d/%d monitors %s", k, n, state)
}

// AssetFinal is the status of an asset when the history ends; ChangedAt
// is zero when it never changed during the history.
type AssetFinal struct {
	Status, Reason string
	ChangedAt      time.Time
}

// StatusHistory returns the monitor transitions of the last week and the
// asset transitions they (and agents going offline) caused, sorted by time.
// Assets in maintenance keep their status and get no event.
func (p *Plan) StatusHistory(anchor time.Time) []StatusEvent {
	events, _ := p.replayStatuses(anchor)
	return events
}

// FinalStatuses returns the end-of-history status of the assets the
// history covers (assets with monitors or with an agent gone silent).
func (p *Plan) FinalStatuses(anchor time.Time) map[string]AssetFinal {
	_, finals := p.replayStatuses(anchor)
	return finals
}

func (p *Plan) replayStatuses(anchor time.Time) ([]StatusEvent, map[string]AssetFinal) {
	var events []StatusEvent
	finals := map[string]AssetFinal{}
	byAsset := map[string][]StatusEvent{}
	monitors := map[string]int{}
	for i := range p.Monitors {
		m := &p.Monitors[i]
		ev := m.MonitorEvents(anchor)
		events = append(events, ev...)
		monitors[m.Asset]++
		byAsset[m.Asset] = append(byAsset[m.Asset], ev...)
	}
	agents := map[string]AgentSpec{}
	for _, h := range p.AgentHosts() {
		agents[h.Host.Key] = h.Host.Agent
	}
	maintenance := map[string]bool{}
	for _, s := range p.Servers {
		maintenance[s.Key] = s.Maintenance
	}
	for _, v := range p.VMs {
		maintenance[v.Key] = v.Maintenance
	}
	for _, key := range p.assetKeys() {
		a, hasAgent := agents[key]
		offline := hasAgent && a.OfflineFor > 0
		if maintenance[key] || (monitors[key] == 0 && !offline) {
			continue
		}
		changes := slices.Clone(byAsset[key])
		if offline {
			changes = append(changes, StatusEvent{Asset: key, To: "offline", At: anchor.Add(-a.OfflineFor + agentOfflineAfter)})
		}
		slices.SortStableFunc(changes, func(x, y StatusEvent) int { return x.At.Compare(y.At) })
		ev, final := assetTransitions(key, hasAgent, monitors[key], changes)
		events = append(events, ev...)
		finals[key] = final
	}
	slices.SortStableFunc(events, func(x, y StatusEvent) int { return x.At.Compare(y.At) })
	return events, finals
}

// assetTransitions folds the time-ordered signal changes of one asset into
// asset status events (only status changes are recorded, like the server)
// and returns its final state.
func assetTransitions(key string, hasAgent bool, nMonitors int, changes []StatusEvent) ([]StatusEvent, AssetFinal) {
	sig := assetSignals{hasAgent: hasAgent, agentOnline: hasAgent, monitorsUp: nMonitors}
	status, reason := assetStatus(sig)
	final := AssetFinal{Status: status, Reason: reason}
	var out []StatusEvent
	for _, c := range changes {
		switch c.To {
		case "offline":
			sig.agentOnline = false
		case "down":
			sig.monitorsUp, sig.monitorsDown = sig.monitorsUp-1, sig.monitorsDown+1
		case "up":
			sig.monitorsUp, sig.monitorsDown = sig.monitorsUp+1, sig.monitorsDown-1
		}
		next, why := assetStatus(sig)
		if next != final.Status {
			out = append(out, StatusEvent{Asset: key, From: final.Status, To: next, Reason: why, At: c.At})
			final.ChangedAt = c.At
		}
		final.Status, final.Reason = next, why
	}
	return out, final
}

// assetKeys lists the servers and VMs in plan order.
func (p *Plan) assetKeys() []string {
	out := make([]string, 0, len(p.Servers)+len(p.VMs))
	for _, s := range p.Servers {
		out = append(out, s.Key)
	}
	for _, v := range p.VMs {
		out = append(out, v.Key)
	}
	return out
}
