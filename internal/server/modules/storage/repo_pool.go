package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// poolFrom joins the hosting asset and the effective location: a pool
// without its own location inherits the one of its hosting asset (a local
// ZFS pool is where its server is), so location filters find it too.
const poolFrom = `
	  FROM storage_pools p
	  LEFT JOIN assets a ON a.id = p.asset_id
	  LEFT JOIN locations l ON l.id = COALESCE(p.location_id, a.location_id)`

const poolSelect = `
	SELECT p.id, p.name, p.type, p.total_bytes, p.used_bytes, p.shared, p.content, p.enabled,
	       p.source, p.external_ref, p.notes, p.created_at, p.updated_at,
	       a.id, a.kind, a.name, a.status, l.id, l.name,
	       COALESCE(al.allocated, 0)::bigint, COALESCE(al.cnt, 0)::int` + poolFrom + `
	  LEFT JOIN LATERAL (
	       SELECT sum(s.size_bytes) AS allocated, count(*) AS cnt
	         FROM storage_allocations s WHERE s.pool_id = p.id) al ON true`

func scanPool(row pgx.Row) (Pool, error) {
	var p Pool
	var asset assetRefCols
	var loc namedRefCols
	dest := []any{&p.ID, &p.Name, &p.Type, &p.TotalBytes, &p.UsedBytes, &p.Shared, &p.Content, &p.Enabled,
		&p.Source, &p.ExternalRef, &p.Notes, &p.CreatedAt, &p.UpdatedAt}
	dest = append(dest, asset.dest()...)
	dest = append(dest, loc.dest()...)
	dest = append(dest, &p.AllocatedBytes, &p.AllocationCount)
	if err := row.Scan(dest...); err != nil {
		return Pool{}, err
	}
	if p.Content == nil {
		p.Content = []string{}
	}
	p.Asset, p.Location = asset.ref(), loc.ref()
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	p.fillComputed()
	return p, nil
}

// poolFilter holds the GET /storage/pools query.
type poolFilter struct {
	AssetID    string
	LocationID string
	Type       string
	Source     string
	Q          string
	Sort       string
	Page       httpx.Page
}

// poolSorts is the ORDER BY allow-list of GET /storage/pools.
var poolSorts = map[string]string{
	"":             "lower(p.name)",
	"name":         "lower(p.name)",
	"-name":        "lower(p.name) DESC",
	"usage_pct":    "(p.used_bytes::float8 / NULLIF(p.total_bytes, 0)) ASC NULLS FIRST",
	"-usage_pct":   "(p.used_bytes::float8 / NULLIF(p.total_bytes, 0)) DESC NULLS LAST",
	"total_bytes":  "p.total_bytes",
	"-total_bytes": "p.total_bytes DESC",
	"created_at":   "p.created_at",
	"-created_at":  "p.created_at DESC",
}

func (f poolFilter) where() *where {
	w := &where{}
	if f.AssetID != "" {
		w.add(`p.asset_id = $%d`, f.AssetID)
	}
	if f.LocationID != "" {
		w.add(`COALESCE(p.location_id, a.location_id) = $%d`, f.LocationID)
	}
	if f.Type != "" {
		w.add(`p.type = $%d`, f.Type)
	}
	if f.Source != "" {
		w.add(`p.source = $%d`, f.Source)
	}
	if f.Q != "" {
		w.add(`(p.name ILIKE $%[1]d OR p.notes ILIKE $%[1]d OR a.name ILIKE $%[1]d)`, likePattern(f.Q))
	}
	return w
}

func listPools(ctx context.Context, q db.Querier, f poolFilter) ([]Pool, int, error) {
	w := f.where()
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*)`+poolFrom+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order, ok := poolSorts[f.Sort]
	if !ok {
		order = poolSorts[""]
	}
	limit, args := w.page(f.Page)
	rows, err := q.Query(ctx, poolSelect+w.sql()+` ORDER BY `+order+`, p.id`+limit, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Pool{}
	for rows.Next() {
		p, err := scanPool(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// getPool loads one pool; 404 when missing.
func getPool(ctx context.Context, q db.Querier, id string) (Pool, error) {
	p, err := scanPool(q.QueryRow(ctx, poolSelect+` WHERE p.id = $1`, id))
	if db.IsNoRows(err) {
		return Pool{}, httpx.NotFound("Storage pool")
	}
	return p, err
}

// lockPool loads the stored (not effective) editable state and source of a
// pool, locking the row until the end of tx.
func lockPool(ctx context.Context, tx pgx.Tx, id string) (poolFields, string, error) {
	var f poolFields
	var source string
	err := tx.QueryRow(ctx, `
		SELECT name, type, asset_id, location_id, total_bytes, used_bytes, shared, content, enabled, notes, source
		  FROM storage_pools WHERE id = $1 FOR UPDATE`, id).
		Scan(&f.Name, &f.Type, &f.AssetID, &f.LocationID, &f.TotalBytes, &f.UsedBytes, &f.Shared,
			&f.Content, &f.Enabled, &f.Notes, &source)
	if db.IsNoRows(err) {
		return f, "", httpx.NotFound("Storage pool")
	}
	return f, source, err
}

func insertPool(ctx context.Context, q db.Querier, f *poolFields) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO storage_pools (name, type, asset_id, location_id, total_bytes, used_bytes,
		                           shared, content, enabled, notes, source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'manual')
		RETURNING id`,
		f.Name, f.Type, f.AssetID, f.LocationID, f.TotalBytes, f.UsedBytes,
		f.Shared, f.Content, f.Enabled, f.Notes).Scan(&id)
	return id, err
}

// updatePool rewrites every editable column of a manual pool.
func updatePool(ctx context.Context, q db.Querier, id string, f *poolFields) error {
	_, err := q.Exec(ctx, `
		UPDATE storage_pools SET name = $2, type = $3, asset_id = $4, location_id = $5,
		       total_bytes = $6, used_bytes = $7, shared = $8, content = $9, enabled = $10,
		       notes = $11, updated_at = now()
		 WHERE id = $1`,
		id, f.Name, f.Type, f.AssetID, f.LocationID, f.TotalBytes, f.UsedBytes,
		f.Shared, f.Content, f.Enabled, f.Notes)
	return err
}

// updatePoolUserFields writes the only fields discovery never overwrites.
func updatePoolUserFields(ctx context.Context, q db.Querier, id string, locationID *string, notes string) error {
	_, err := q.Exec(ctx, `
		UPDATE storage_pools SET location_id = $2, notes = $3, updated_at = now() WHERE id = $1`,
		id, locationID, notes)
	return err
}

// deletePool deletes a pool (allocations cascade) and returns its name,
// source and external reference.
func deletePool(ctx context.Context, q db.Querier, id string) (name, source string, ref *string, err error) {
	err = q.QueryRow(ctx, `DELETE FROM storage_pools WHERE id = $1 RETURNING name, source, external_ref`, id).
		Scan(&name, &source, &ref)
	if db.IsNoRows(err) {
		return "", "", nil, httpx.NotFound("Storage pool")
	}
	return name, source, ref, err
}

// recordPoolTombstone records that a discovered pool was deleted from the
// storage UI, so discovery never re-creates it from a later inventory report.
func recordPoolTombstone(ctx context.Context, q db.Querier, ref, name string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO deleted_discovered_assets (external_ref, kind, name)
		VALUES ($1, 'storage_pool', $2)
		ON CONFLICT (external_ref) DO UPDATE
		  SET name = EXCLUDED.name, deleted_at = now()`, ref, name)
	return err
}
