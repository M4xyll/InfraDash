package telemetry

import (
	"context"
	"runtime/debug"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

// Background job schedule.
const (
	rollupInterval      = 5 * time.Minute
	rollupInitialDelay  = 30 * time.Second
	retentionInterval   = time.Hour
	retentionDelay      = 3 * time.Minute
	publishInitialDelay = 5 * time.Second
	watchInterval       = 5 * time.Second
	pruneInterval       = time.Minute
	limiterIdle         = 2 * time.Hour
	enrollLimiterIdle   = 10 * time.Minute
	jobTimeout          = 10 * time.Minute
	quickJobTimeout     = 4 * time.Second
)

// startJobs launches the background jobs; they stop with ctx.
func (m *Module) startJobs(ctx context.Context) {
	go m.enrollLimiter.Run(ctx, enrollLimiterIdle)

	rollups := &rollupJob{m: m}
	m.every(ctx, "rollups", rollupInitialDelay, rollupInterval, jobTimeout, rollups.run)
	m.every(ctx, "retention", retentionDelay, retentionInterval, jobTimeout, m.applyRetention)
	// The bandwidth publisher follows the realtime.update_ms setting, so the
	// loop re-reads it (cached) before every tick instead of a fixed interval.
	go m.publisherLoop(ctx)
	// The first watcher run initialises the connection states without
	// publishing, hence no initial delay.
	m.every(ctx, "connection watcher", 0, watchInterval, quickJobTimeout, m.watchConnections)
	m.every(ctx, "cache pruning", pruneInterval, pruneInterval, quickJobTimeout, m.pruneCaches)
}

// publisherLoop publishes bandwidth.total every realtime.update_ms until ctx
// is done; setting changes take effect on the next tick.
func (m *Module) publisherLoop(ctx context.Context) {
	timer := time.NewTimer(publishInitialDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		m.runJob(ctx, "bandwidth publisher", quickJobTimeout, m.publishBandwidthTotal)
		timer.Reset(m.publishInterval())
	}
}

// publishInterval returns the configured cadence of bandwidth.total events,
// clamped to the bounds of the setting.
func (m *Module) publishInterval() time.Duration {
	ms := m.settings.Int(settings.RealtimeUpdateMs)
	if ms < 500 {
		ms = 500
	}
	if ms > 10_000 {
		ms = 10_000
	}
	return time.Duration(ms) * time.Millisecond
}

// every runs fn after delay then every interval until ctx is done. Each run
// has its own timeout and survives panics, so one bad run never stops a job.
func (m *Module) every(ctx context.Context, name string, delay, interval, timeout time.Duration,
	fn func(context.Context) error) {
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			m.runJob(ctx, name, timeout, fn)
			timer.Reset(interval)
		}
	}()
}

func (m *Module) runJob(ctx context.Context, name string, timeout time.Duration, fn func(context.Context) error) {
	defer func() {
		if p := recover(); p != nil {
			m.log.Error("telemetry: background job panicked", "job", name, "panic", p, "stack", string(debug.Stack()))
		}
	}()
	jctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := fn(jctx); err != nil && ctx.Err() == nil {
		m.log.WarnContext(ctx, "telemetry: background job failed", "job", name, "err", err)
	}
}

// publishBandwidthTotal publishes bandwidth.total from the live cache.
func (m *Module) publishBandwidthTotal(ctx context.Context) error {
	servers, err := m.repo.serverCapacities(ctx)
	if err != nil {
		return err
	}
	t := m.bandwidthTotal(servers)
	m.bus.Publish(events.BandwidthTotal, events.BandwidthTotalData{
		TS: m.now().UTC(), RxBps: t.RxBps, TxBps: t.TxBps, CapacityMbps: t.CapacityMbps, UsagePct: t.UsagePct,
	})
	return nil
}

// watchConnections publishes agent.connection_changed for agents whose online
// state changed since the previous run (agents going silent, revoked or
// deleted; coming back online is normally published by the report itself).
func (m *Module) watchConnections(ctx context.Context) error {
	takenAt := m.now()
	snapshot, err := m.repo.agentConnections(ctx)
	if err != nil {
		return err
	}
	for _, c := range m.conns.sync(snapshot, takenAt) {
		m.bus.Publish(events.AgentConnectionChanged, events.AgentConnectionChangedData{
			AgentID: c.AgentID, AssetID: c.AssetID, Online: c.Online})
	}
	return nil
}

// pruneCaches evicts stale live samples, idle report limiters and throttle
// keys.
func (m *Module) pruneCaches(context.Context) error {
	now := m.now()
	m.live.Prune()
	m.reportLimiter.prune(now, limiterIdle)
	m.warnings.prune(now)
	return nil
}
