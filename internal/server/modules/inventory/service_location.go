package inventory

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/events"
)

func (m *Module) auditLocation(ctx context.Context, action, id string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "location", TargetID: id, Metadata: meta})
}

// createLocation validates and stores a new location.
func (m *Module) createLocation(ctx context.Context, in *locationRequest) (Location, error) {
	f := applyLocationRequest(locationFields{}, in)
	if err := validateLocation(f); err != nil {
		return Location{}, err
	}
	id, err := insertLocation(ctx, m.pool, f)
	if err != nil {
		return Location{}, err
	}
	m.auditLocation(ctx, "location.create", id, map[string]any{"name": f.Name, "kind": f.Kind})
	return getLocation(ctx, m.pool, id)
}

// updateLocation applies a partial update; the row is locked so concurrent
// patches of different fields do not overwrite each other.
func (m *Module) updateLocation(ctx context.Context, id string, in *locationRequest) (Location, error) {
	var changed []string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := lockLocation(ctx, tx, id)
		if err != nil {
			return err
		}
		next := applyLocationRequest(cur, in)
		if err := validateLocation(next); err != nil {
			return err
		}
		if changed = changedLocationFields(cur, next); len(changed) == 0 {
			return nil
		}
		return updateLocation(ctx, tx, id, next)
	})
	if err != nil {
		return Location{}, err
	}
	if len(changed) > 0 {
		m.auditLocation(ctx, "location.update", id, map[string]any{"fields": changed})
	}
	return getLocation(ctx, m.pool, id)
}

// deleteLocation removes a location; its assets keep existing with
// location_id = NULL (foreign key ON DELETE SET NULL) and are announced as
// updated.
func (m *Module) deleteLocation(ctx context.Context, id string) error {
	var name string
	var moved []assetKey
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := lockLocation(ctx, tx, id)
		if err != nil {
			return err
		}
		name = cur.Name
		if moved, err = locationAssets(ctx, tx, id); err != nil {
			return err
		}
		return deleteLocation(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	m.auditLocation(ctx, "location.delete", id, map[string]any{"name": name, "unassigned_assets": len(moved)})
	m.publishAll(events.AssetUpdated, moved)
	return nil
}
