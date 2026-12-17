package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

const (
	// defaultWatchInterval is how often capacities are checked against
	// their thresholds.
	defaultWatchInterval = 60 * time.Second
	// watchTimeout bounds one check (two small queries).
	watchTimeout = 30 * time.Second
)

// runWatcher checks thresholds every watchInterval until ctx ends.
func (m *Module) runWatcher(ctx context.Context) {
	ticker := time.NewTicker(m.watchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := m.safeCheckThresholds(ctx); err != nil && ctx.Err() == nil {
				m.log.WarnContext(ctx, "storage: threshold check failed", "err", err)
			}
		}
	}
}

// safeCheckThresholds runs one check, turning a panic into an error so the
// watcher goroutine survives it.
func (m *Module) safeCheckThresholds(ctx context.Context) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, watchTimeout)
	defer cancel()
	return m.checkThresholds(ctx)
}

// checkThresholds loads current capacities and publishes storage.threshold
// for every pool or backup target that crossed above its threshold.
func (m *Module) checkThresholds(ctx context.Context) error {
	pools, err := listPoolCapacities(ctx, m.pool)
	if err != nil {
		return fmt.Errorf("load pools: %w", err)
	}
	// Backup targets only raise alerts while the backups module is on.
	var targets []targetCapacity
	if features.Enabled(m.settings, features.Backups) {
		if targets, err = listTargetCapacities(ctx, m.pool); err != nil {
			return fmt.Errorf("load backup targets: %w", err)
		}
	}
	warnPct := float64(m.settings.Int(settings.AlertsStorageWarnPct))
	for _, ev := range m.thresholds.evaluate(pools, targets, warnPct) {
		m.log.InfoContext(ctx, "storage: usage threshold crossed",
			"kind", ev.Kind, "id", ev.PoolID, "name", ev.Name, "usage_pct", ev.UsagePct)
		m.bus.Publish(events.StorageThreshold, ev)
	}
	return nil
}
