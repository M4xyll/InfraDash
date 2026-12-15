package storage

import (
	"context"

	"github.com/infradash/infradash/internal/server/db"
)

// listPoolCapacities returns the capacity row of every pool.
func listPoolCapacities(ctx context.Context, q db.Querier) ([]poolCapacity, error) {
	rows, err := q.Query(ctx, `
		SELECT id, name, type, total_bytes, used_bytes, enabled FROM storage_pools ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []poolCapacity{}
	for rows.Next() {
		var p poolCapacity
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.TotalBytes, &p.UsedBytes, &p.Enabled); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// sumAllocations returns the total size of every allocation.
func sumAllocations(ctx context.Context, q db.Querier) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `SELECT COALESCE(sum(size_bytes), 0)::bigint FROM storage_allocations`).Scan(&n)
	return n, err
}

// listTargetCapacities returns the capacity row of every backup target.
func listTargetCapacities(ctx context.Context, q db.Querier) ([]targetCapacity, error) {
	rows, err := q.Query(ctx, `
		SELECT id, name, total_bytes, used_bytes, warn_threshold_pct FROM backup_targets ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []targetCapacity{}
	for rows.Next() {
		var t targetCapacity
		if err := rows.Scan(&t.ID, &t.Name, &t.TotalBytes, &t.UsedBytes, &t.WarnThresholdPct); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
