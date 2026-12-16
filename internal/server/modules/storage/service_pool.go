package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

// Audit target types.
const (
	auditPool       = "storage_pool"
	auditAllocation = "storage_allocation"
	auditTarget     = "backup_target"
	auditJob        = "backup_job"
)

func (m *Module) auditLog(ctx context.Context, action, targetType, id string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: targetType, TargetID: id, Metadata: meta})
}

// summary computes GET /storage/summary from one consistent snapshot.
func (m *Module) summary(ctx context.Context) (Summary, error) {
	var (
		pools     []poolCapacity
		targets   []targetCapacity
		allocated int64
	)
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, m.pool, opts, func(tx pgx.Tx) error {
		var err error
		if pools, err = listPoolCapacities(ctx, tx); err != nil {
			return err
		}
		if allocated, err = sumAllocations(ctx, tx); err != nil {
			return err
		}
		targets, err = listTargetCapacities(ctx, tx)
		return err
	})
	if err != nil {
		return Summary{}, err
	}
	warnPct := float64(m.settings.Int(settings.AlertsStorageWarnPct))
	return buildSummary(pools, allocated, targets, warnPct), nil
}

// createPool creates a manual pool.
func (m *Module) createPool(ctx context.Context, in *createPoolRequest) (Pool, error) {
	f := in.fields()
	if err := validatePool(&f, in.TotalBytes == nil); err != nil {
		return Pool{}, err
	}
	var id string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := checkRefs(ctx, tx,
			refCheck{"asset_id", refAsset, f.AssetID},
			refCheck{"location_id", refLocation, f.LocationID}); err != nil {
			return err
		}
		var err error
		id, err = insertPool(ctx, tx, &f)
		return err
	})
	if err != nil {
		return Pool{}, mapWriteError(err)
	}
	m.auditLog(ctx, "storage.pool.create", auditPool, id, map[string]any{
		"name": f.Name, "type": f.Type, "total_bytes": f.TotalBytes,
	})
	return getPool(ctx, m.pool, id)
}

// updatePool edits a pool. Discovered pools accept only location_id and
// notes: everything else is overwritten by discovery on the next report.
func (m *Module) updatePool(ctx context.Context, id string, in *updatePoolRequest) (Pool, error) {
	var name string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, source, err := lockPool(ctx, tx, id)
		if err != nil {
			return err
		}
		f := in.apply(cur)
		if source != sourceManual {
			if err := validateDiscoveredPoolPatch(in, &f); err != nil {
				return err
			}
		} else if err := validatePool(&f, false); err != nil {
			return err
		}
		name = f.Name
		if err := checkRefs(ctx, tx,
			refCheck{"asset_id", refAsset, changedRef(in.AssetID, f.AssetID)},
			refCheck{"location_id", refLocation, changedRef(in.LocationID, f.LocationID)}); err != nil {
			return err
		}
		if source != sourceManual {
			return updatePoolUserFields(ctx, tx, id, f.LocationID, f.Notes)
		}
		return updatePool(ctx, tx, id, &f)
	})
	if err != nil {
		return Pool{}, mapWriteError(err)
	}
	m.auditLog(ctx, "storage.pool.update", auditPool, id, map[string]any{
		"name": name, "fields": in.changedFields(),
	})
	return getPool(ctx, m.pool, id)
}

// deletePool deletes a pool and its allocations. Discovered pools may be
// deleted too (stale storages of a decommissioned cluster); a pool still
// reported comes back with the next discovery.
func (m *Module) deletePool(ctx context.Context, id string) error {
	var name, source string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		var ref *string
		var err error
		if name, source, ref, err = deletePool(ctx, tx, id); err != nil {
			return err
		}
		// A discovered pool deleted here must not be brought back by the
		// next inventory report.
		if ref != nil && *ref != "" && source != sourceManual {
			return recordPoolTombstone(ctx, tx, *ref, name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	m.auditLog(ctx, "storage.pool.delete", auditPool, id, map[string]any{"name": name, "source": source})
	return nil
}

// changedRef returns the reference to verify: only ids set by the request
// (an untouched stored reference is guaranteed by its foreign key).
func changedRef(n nullable[string], value *string) *string {
	if !n.Set {
		return nil
	}
	return value
}
