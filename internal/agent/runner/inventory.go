package runner

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/agent/collector"
)

// inventoryResult is a finished collection.
type inventoryResult struct {
	sample *collector.InventorySample
	reason reason
	at     time.Time // collection start
}

// maybeStartInventory starts a background collection when one is due.
// Collections run outside the report loop: a Proxmox discovery with slow
// guest agents can take far longer than a report interval, and live metrics
// must not wait for it.
func (r *Runner) maybeStartInventory(ctx context.Context, now time.Time) {
	if r.invRunning || r.unauthorized {
		return
	}
	var pendingAt time.Time
	if r.pending != nil {
		pendingAt = r.pending.at
	}
	why, due := r.sched.due(now, pendingAt)
	if !due {
		return
	}
	r.log.Debug("collecting inventory", "reason", string(why))
	r.launchInventory(ctx, now, why)
}

// startInventory starts the startup collection.
func (r *Runner) startInventory(ctx context.Context, now time.Time) {
	why, _ := r.sched.due(now, time.Time{})
	r.launchInventory(ctx, now, why)
}

func (r *Runner) launchInventory(ctx context.Context, now time.Time, why reason) {
	r.sched.started(now)
	r.invRunning = true
	t := toggles(r.cfg)
	go func() {
		// The channel has room for this single in-flight result: never blocks.
		r.invResults <- inventoryResult{sample: r.collector.Inventory(ctx, t), reason: why, at: now}
	}()
}

// drainInventory consumes a finished collection, if any.
func (r *Runner) drainInventory() {
	select {
	case res := <-r.invResults:
		r.onInventory(res)
	default:
	}
}

// onInventory keeps a finished collection for the next report when it must
// be sent (always, except an unchanged change check).
func (r *Runner) onInventory(res inventoryResult) {
	r.invRunning = false
	if res.sample == nil || res.sample.Inventory == nil {
		return
	}
	if !r.sched.offer(res.reason, res.sample.Hash) {
		r.log.Debug("inventory unchanged", "reason", string(res.reason))
		return
	}
	r.pending = &res
}
