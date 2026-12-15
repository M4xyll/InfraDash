package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

const allocationFrom = `
	  FROM storage_allocations s
	  JOIN storage_pools p ON p.id = s.pool_id
	  LEFT JOIN assets a ON a.id = s.asset_id`

const allocationSelect = `
	SELECT s.id, s.name, s.size_bytes, s.source, s.notes, s.created_at, s.updated_at,
	       p.id, p.name, a.id, a.kind, a.name, a.status` + allocationFrom

func scanAllocation(row pgx.Row) (Allocation, error) {
	var x Allocation
	var asset assetRefCols
	dest := []any{&x.ID, &x.Name, &x.SizeBytes, &x.Source, &x.Notes, &x.CreatedAt, &x.UpdatedAt,
		&x.Pool.ID, &x.Pool.Name}
	dest = append(dest, asset.dest()...)
	if err := row.Scan(dest...); err != nil {
		return Allocation{}, err
	}
	x.Asset = asset.ref()
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return x, nil
}

// allocationFilter holds the GET /storage/allocations query.
type allocationFilter struct {
	PoolID  string
	AssetID string
	Page    httpx.Page
}

func listAllocations(ctx context.Context, q db.Querier, f allocationFilter) ([]Allocation, int, error) {
	w := &where{}
	if f.PoolID != "" {
		w.add(`s.pool_id = $%d`, f.PoolID)
	}
	if f.AssetID != "" {
		w.add(`s.asset_id = $%d`, f.AssetID)
	}
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*)`+allocationFrom+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, args := w.page(f.Page)
	rows, err := q.Query(ctx, allocationSelect+w.sql()+
		` ORDER BY lower(p.name), lower(s.name), s.id`+limit, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Allocation{}
	for rows.Next() {
		x, err := scanAllocation(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

func getAllocation(ctx context.Context, q db.Querier, id string) (Allocation, error) {
	x, err := scanAllocation(q.QueryRow(ctx, allocationSelect+` WHERE s.id = $1`, id))
	if db.IsNoRows(err) {
		return Allocation{}, httpx.NotFound("Storage allocation")
	}
	return x, err
}

// lockAllocation loads the editable state and source of an allocation,
// locking the row until the end of tx.
func lockAllocation(ctx context.Context, tx pgx.Tx, id string) (allocationFields, string, error) {
	var f allocationFields
	var source string
	err := tx.QueryRow(ctx, `
		SELECT pool_id, asset_id, name, size_bytes, notes, source
		  FROM storage_allocations WHERE id = $1 FOR UPDATE`, id).
		Scan(&f.PoolID, &f.AssetID, &f.Name, &f.SizeBytes, &f.Notes, &source)
	if db.IsNoRows(err) {
		return f, "", httpx.NotFound("Storage allocation")
	}
	return f, source, err
}

func insertAllocation(ctx context.Context, q db.Querier, f *allocationFields) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO storage_allocations (pool_id, asset_id, name, size_bytes, notes, source)
		VALUES ($1, $2, $3, $4, $5, 'manual')
		RETURNING id`, f.PoolID, f.AssetID, f.Name, f.SizeBytes, f.Notes).Scan(&id)
	return id, err
}

func updateAllocation(ctx context.Context, q db.Querier, id string, f *allocationFields) error {
	_, err := q.Exec(ctx, `
		UPDATE storage_allocations SET pool_id = $2, asset_id = $3, name = $4, size_bytes = $5,
		       notes = $6, updated_at = now()
		 WHERE id = $1`, id, f.PoolID, f.AssetID, f.Name, f.SizeBytes, f.Notes)
	return err
}

func deleteAllocation(ctx context.Context, q db.Querier, id string) error {
	_, err := q.Exec(ctx, `DELETE FROM storage_allocations WHERE id = $1`, id)
	return err
}
