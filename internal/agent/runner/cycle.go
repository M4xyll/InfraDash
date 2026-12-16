package runner

import (
	"context"
	"errors"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/collector"
	"github.com/M4xyll/InfraDash/internal/agent/transport"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// cycle performs one report and returns the delay before the next one.
func (r *Runner) cycle(ctx context.Context) time.Duration {
	start := r.clock.Now()
	r.drainInventory()
	if r.unauthorized {
		r.tryReload(ctx)
	}
	r.maybeStartInventory(ctx, start)

	liveCtx, cancel := context.WithTimeout(ctx, maxCycleCollectDelay)
	live := r.collector.Live(liveCtx, toggles(r.cfg))
	cancel()

	var inv *inventoryResult
	if r.pending != nil {
		inv = r.pending
	}
	rep := r.buildReport(live, inv)
	resp, err := r.transport.Report(ctx, rep)
	if err != nil && inv != nil && errors.Is(err, transport.ErrPayloadTooLarge) {
		r.log.Error("the server refused the inventory as too large; sending metrics without it",
			"guests", len(inv.sample.Inventory.Guests), "containers", len(inv.sample.Inventory.Containers),
			"interfaces", len(inv.sample.Inventory.Interfaces), "err", err)
		r.sched.refusedTooLarge(inv.sample.Hash, r.clock.Now())
		r.pending, inv = nil, nil
		rep.Inventory = nil
		resp, err = r.transport.Report(ctx, rep)
	}
	return r.handleOutcome(ctx, start, inv, resp, err)
}

// buildReport assembles the protocol report.
func (r *Runner) buildReport(live *collector.LiveSample, inv *inventoryResult) *protocol.Report {
	rep := &protocol.Report{
		ProtocolVersion: protocol.Version,
		AgentVersion:    r.version,
		Timestamp:       live.At.UTC(),
		Metrics:         live.Metrics,
		Guests:          live.Guests,
		Capabilities:    live.Capabilities,
		Disks:           live.Disks,
	}
	if inv != nil {
		rep.Inventory = inv.sample.Inventory
	}
	return rep
}

// tryReload picks up new credentials after a 401 (re-enrollment while
// running).
func (r *Runner) tryReload(ctx context.Context) {
	if r.reload == nil {
		return
	}
	creds, err := r.reload(ctx)
	if err != nil {
		r.log.Warn("cannot reload the agent configuration", "err", err)
		return
	}
	if creds == nil || creds.Transport == nil {
		return
	}
	r.transport = creds.Transport
	r.status.setIdentity(creds.AgentID, creds.ServerURL)
	r.log.Info("new agent credentials loaded from the configuration file", "agent_id", creds.AgentID, "server_url", creds.ServerURL)
}

// nextDelay is the report interval minus the time the cycle took.
func (r *Runner) nextDelay(start time.Time) time.Duration {
	d := reportInterval(r.cfg) - r.clock.Now().Sub(start)
	return max(d, minCycleDelay)
}
