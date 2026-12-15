package monitoring

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// transition is a monitor status change to publish after commit.
type transition struct {
	from, to string
}

// createMonitor validates and stores a monitor, then schedules it.
func (m *Module) createMonitor(ctx context.Context, in *createMonitorRequest) (Monitor, error) {
	cfg := in.toConfig()
	if err := validateConfig(&cfg); err != nil {
		return Monitor{}, err
	}
	status := statusUnknown
	if !cfg.Enabled {
		status = statusPaused
	}
	var id string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := checkAsset(ctx, tx, cfg.AssetID); err != nil {
			return err
		}
		var err error
		id, err = insertMonitor(ctx, tx, &cfg, status)
		return err
	})
	if err != nil {
		return Monitor{}, mapMonitorError(err)
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "monitor.create", TargetType: "monitor", TargetID: id,
		Metadata: map[string]any{"name": cfg.Name, "type": cfg.Type, "asset_id": cfg.AssetID},
	})
	m.reschedule(id, &cfg)
	if cfg.AssetID != nil {
		m.kickEngine()
	}
	return getMonitor(ctx, m.pool, id)
}

// updateMonitor applies a partial update. Disabling pauses the monitor,
// enabling resets it to unknown (both recorded as transitions).
func (m *Module) updateMonitor(ctx context.Context, id string, in *updateMonitorRequest) (Monitor, error) {
	var cfg monitorConfig
	var changed []string
	var before Monitor
	var tr *transition
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		var err error
		if before, err = lockMonitor(ctx, tx, id); err != nil {
			return err
		}
		cfg = configOf(&before)
		changed = in.apply(&cfg)
		if err := validateConfig(&cfg); err != nil {
			return err
		}
		if in.AssetID.Set {
			if err := checkAsset(ctx, tx, cfg.AssetID); err != nil {
				return err
			}
		}
		if err := updateMonitorConfig(ctx, tx, id, &cfg); err != nil {
			return err
		}
		tr = pauseTransition(before.Enabled, cfg.Enabled, before.Status)
		if tr == nil {
			return nil
		}
		now := m.now().UTC()
		if err := setMonitorStatus(ctx, tx, id, tr.to, now); err != nil {
			return err
		}
		reason := "monitor paused"
		if tr.to == statusUnknown {
			reason = "monitor resumed"
		}
		return insertMonitorEvent(ctx, tx, id, tr.from, tr.to, reason, now)
	})
	if err != nil {
		return Monitor{}, mapMonitorError(err)
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "monitor.update", TargetType: "monitor", TargetID: id,
		Metadata: map[string]any{"name": cfg.Name, "fields": changed},
	})
	m.reschedule(id, &cfg)
	after, err := getMonitor(ctx, m.pool, id)
	if err != nil {
		return Monitor{}, err
	}
	if tr != nil {
		m.monitorStatusChanged(&after, tr.from, tr.to, "")
	}
	if before.Asset != nil || cfg.AssetID != nil {
		m.kickEngine()
	}
	return after, nil
}

// pauseTransition returns the status change implied by toggling enabled.
func pauseTransition(wasEnabled, enabled bool, status string) *transition {
	switch {
	case wasEnabled && !enabled && status != statusPaused:
		return &transition{from: status, to: statusPaused}
	case !wasEnabled && enabled:
		return &transition{from: status, to: statusUnknown}
	}
	return nil
}

// deleteMonitor removes a monitor and unschedules it.
func (m *Module) deleteMonitor(ctx context.Context, id string) error {
	mon, err := loadMonitor(ctx, m.pool, id)
	if err != nil {
		return err
	}
	ok, err := deleteMonitorRow(ctx, m.pool, id)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("Monitor")
	}
	m.sched.notify(schedUpdate{ID: id, Active: false})
	m.audit.Log(ctx, audit.Entry{
		Action: "monitor.delete", TargetType: "monitor", TargetID: id,
		Metadata: map[string]any{"name": mon.Name, "type": mon.Type},
	})
	if mon.Asset != nil {
		m.kickEngine()
	}
	return nil
}

// reschedule tells the scheduler about the new configuration.
func (m *Module) reschedule(id string, cfg *monitorConfig) {
	m.sched.notify(schedUpdate{
		ID: id, Active: cfg.Enabled, Interval: time.Duration(cfg.IntervalSeconds) * time.Second,
	})
}

// checkAsset verifies that the optional asset exists.
func checkAsset(ctx context.Context, q db.Querier, assetID *string) error {
	if assetID == nil {
		return nil
	}
	ok, err := assetExists(ctx, q, *assetID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.FieldError("asset_id", "does not exist")
	}
	return nil
}

// mapMonitorError maps constraint violations to explicit client errors.
func mapMonitorError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsForeignKeyViolation(err):
		return httpx.FieldError("asset_id", "does not exist").WithCause(err)
	case db.IsCheckViolation(err):
		return httpx.Validation(map[string]string{"monitor": "a value is out of the allowed range"}).WithCause(err)
	}
	return err
}
