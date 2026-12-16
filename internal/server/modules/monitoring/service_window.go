package monitoring

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// createWindow validates and stores a maintenance window, then kicks the
// status engine so an asset inside its new window switches right away.
func (m *Module) createWindow(ctx context.Context, in *windowRequest) (MaintenanceWindow, error) {
	c, err := validateWindow(windowConfig{}, in, true)
	if err != nil {
		return MaintenanceWindow{}, err
	}
	var id string
	err = db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := checkWindowAsset(ctx, tx, c.AssetID); err != nil {
			return err
		}
		n, err := assetWindowCount(ctx, tx, c.AssetID)
		if err != nil {
			return err
		}
		if n >= maxWindowCount {
			return httpx.FieldError("asset_id", "already has the maximum number of maintenance windows")
		}
		id, err = insertWindow(ctx, tx, &c)
		return err
	})
	if err != nil {
		return MaintenanceWindow{}, mapWindowError(err)
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "maintenance_window.create", TargetType: "maintenance_window", TargetID: id,
		Metadata: map[string]any{"name": c.Name, "asset_id": c.AssetID,
			"weekdays": c.Weekdays, "start_minute": c.StartMinute, "duration_minutes": c.DurationMinutes},
	})
	m.kickEngine()
	return getWindow(ctx, m.pool, id)
}

// updateWindow applies a partial update and kicks the status engine.
func (m *Module) updateWindow(ctx context.Context, id string, in *windowRequest) (MaintenanceWindow, error) {
	var c windowConfig
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		base, err := lockWindow(ctx, tx, id)
		if err != nil {
			return err
		}
		c = windowConfig{
			AssetID: base.Asset.ID, Name: base.Name, Weekdays: base.Weekdays,
			StartMinute: base.StartMinute, DurationMinutes: base.DurationMinutes, Enabled: base.Enabled,
		}
		c, err = validateWindow(c, in, false)
		if err != nil {
			return err
		}
		if err := checkWindowAsset(ctx, tx, c.AssetID); err != nil {
			return err
		}
		return updateWindow(ctx, tx, id, &c)
	})
	if err != nil {
		return MaintenanceWindow{}, mapWindowError(err)
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "maintenance_window.update", TargetType: "maintenance_window", TargetID: id,
		Metadata: map[string]any{"name": c.Name},
	})
	m.kickEngine()
	return getWindow(ctx, m.pool, id)
}

// deleteWindow removes a window and kicks the status engine.
func (m *Module) deleteWindow(ctx context.Context, id string) error {
	w, err := getWindow(ctx, m.pool, id)
	if err != nil {
		return err
	}
	ok, err := deleteWindow(ctx, m.pool, id)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("Maintenance window")
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "maintenance_window.delete", TargetType: "maintenance_window", TargetID: id,
		Metadata: map[string]any{"name": w.Name, "asset_id": w.Asset.ID},
	})
	m.kickEngine()
	return nil
}

// lockWindow loads a window and locks its row for the transaction.
func lockWindow(ctx context.Context, tx pgx.Tx, id string) (MaintenanceWindow, error) {
	w, err := scanWindow(tx.QueryRow(ctx, windowSelect+` WHERE w.id = $1 FOR UPDATE OF w`, id))
	if db.IsNoRows(err) {
		return MaintenanceWindow{}, httpx.NotFound("Maintenance window")
	}
	return w, err
}

// checkWindowAsset verifies that the asset exists.
func checkWindowAsset(ctx context.Context, q db.Querier, assetID string) error {
	ok, err := assetExists(ctx, q, assetID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.FieldError("asset_id", "does not exist")
	}
	return nil
}

// mapWindowError maps constraint violations to explicit client errors.
func mapWindowError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsForeignKeyViolation(err):
		return httpx.FieldError("asset_id", "does not exist").WithCause(err)
	case db.IsCheckViolation(err):
		return httpx.Validation(map[string]string{"window": "a value is out of the allowed range"}).WithCause(err)
	}
	return err
}
