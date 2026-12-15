package storage

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// errDiscoveredAllocation refuses edits of allocations owned by discovery.
func errDiscoveredAllocation() error {
	return httpx.NewError(http.StatusUnprocessableEntity, httpx.CodeValidation,
		"Discovered allocations are managed by discovery and cannot be modified")
}

// createAllocation creates a manual allocation (also allowed on discovered
// pools, e.g. a consumer discovery cannot see).
func (m *Module) createAllocation(ctx context.Context, in *createAllocationRequest) (Allocation, error) {
	f := in.fields()
	if err := validateAllocation(&f, in.SizeBytes == nil); err != nil {
		return Allocation{}, err
	}
	var id string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := checkRefs(ctx, tx,
			refCheck{"pool_id", refPool, &f.PoolID},
			refCheck{"asset_id", refAsset, f.AssetID}); err != nil {
			return err
		}
		var err error
		id, err = insertAllocation(ctx, tx, &f)
		return err
	})
	if err != nil {
		return Allocation{}, mapWriteError(err)
	}
	m.auditLog(ctx, "storage.allocation.create", auditAllocation, id, map[string]any{
		"name": f.Name, "pool_id": f.PoolID, "size_bytes": f.SizeBytes,
	})
	return getAllocation(ctx, m.pool, id)
}

// updateAllocation edits a manual allocation.
func (m *Module) updateAllocation(ctx context.Context, id string, in *updateAllocationRequest) (Allocation, error) {
	var name string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, source, err := lockAllocation(ctx, tx, id)
		if err != nil {
			return err
		}
		if source != sourceManual {
			return errDiscoveredAllocation()
		}
		f := in.apply(cur)
		if err := validateAllocation(&f, false); err != nil {
			return err
		}
		name = f.Name
		var poolRef *string
		if in.PoolID != nil {
			poolRef = &f.PoolID
		}
		if err := checkRefs(ctx, tx,
			refCheck{"pool_id", refPool, poolRef},
			refCheck{"asset_id", refAsset, changedRef(in.AssetID, f.AssetID)}); err != nil {
			return err
		}
		return updateAllocation(ctx, tx, id, &f)
	})
	if err != nil {
		return Allocation{}, mapWriteError(err)
	}
	m.auditLog(ctx, "storage.allocation.update", auditAllocation, id, map[string]any{
		"name": name, "fields": in.changedFields(),
	})
	return getAllocation(ctx, m.pool, id)
}

// deleteAllocation deletes a manual allocation.
func (m *Module) deleteAllocation(ctx context.Context, id string) error {
	var cur allocationFields
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		var source string
		var err error
		if cur, source, err = lockAllocation(ctx, tx, id); err != nil {
			return err
		}
		if source != sourceManual {
			return errDiscoveredAllocation()
		}
		return deleteAllocation(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	m.auditLog(ctx, "storage.allocation.delete", auditAllocation, id, map[string]any{
		"name": cur.Name, "pool_id": cur.PoolID,
	})
	return nil
}
