package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// targetFrom joins the asset and the effective location (own location, else
// the asset's), like pools.
const targetFrom = `
	  FROM backup_targets t
	  LEFT JOIN assets a ON a.id = t.asset_id
	  LEFT JOIN locations l ON l.id = COALESCE(t.location_id, a.location_id)`

const targetSelect = `
	SELECT t.id, t.name, t.type, t.provider, t.endpoint, t.capacity_source, t.mountpoint,
	       t.total_bytes, t.used_bytes, t.warn_threshold_pct, t.capacity_updated_at, t.notes,
	       t.created_at, t.updated_at,
	       a.id, a.kind, a.name, a.status, l.id, l.name,
	       COALESCE(j.cnt, 0)::int, COALESCE(j.failed, 0)::int` + targetFrom + `
	  LEFT JOIN LATERAL (
	       SELECT count(*) AS cnt, count(*) FILTER (WHERE bj.last_status = 'failed') AS failed
	         FROM backup_jobs bj WHERE bj.target_id = t.id) j ON true`

func scanTarget(row pgx.Row) (Target, error) {
	var t Target
	var asset assetRefCols
	var loc namedRefCols
	dest := []any{&t.ID, &t.Name, &t.Type, &t.Provider, &t.Endpoint, &t.CapacitySource, &t.Mountpoint,
		&t.TotalBytes, &t.UsedBytes, &t.WarnThresholdPct, &t.CapacityUpdatedAt, &t.Notes,
		&t.CreatedAt, &t.UpdatedAt}
	dest = append(dest, asset.dest()...)
	dest = append(dest, loc.dest()...)
	dest = append(dest, &t.JobsCount, &t.FailedJobs)
	if err := row.Scan(dest...); err != nil {
		return Target{}, err
	}
	t.Asset, t.Location = asset.ref(), loc.ref()
	t.CapacityUpdatedAt = utcPtr(t.CapacityUpdatedAt)
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	t.fillComputed()
	return t, nil
}

// targetFilter holds the GET /backups/targets query.
type targetFilter struct {
	Q    string
	Type string
	Sort string
	Page httpx.Page
}

// targetSorts is the ORDER BY allow-list of GET /backups/targets.
var targetSorts = map[string]string{
	"":             "lower(t.name)",
	"name":         "lower(t.name)",
	"-name":        "lower(t.name) DESC",
	"usage_pct":    "(t.used_bytes::float8 / NULLIF(t.total_bytes, 0)) ASC NULLS FIRST",
	"-usage_pct":   "(t.used_bytes::float8 / NULLIF(t.total_bytes, 0)) DESC NULLS LAST",
	"total_bytes":  "t.total_bytes",
	"-total_bytes": "t.total_bytes DESC",
	"created_at":   "t.created_at",
	"-created_at":  "t.created_at DESC",
}

func listTargets(ctx context.Context, q db.Querier, f targetFilter) ([]Target, int, error) {
	w := &where{}
	if f.Type != "" {
		w.add(`t.type = $%d`, f.Type)
	}
	if f.Q != "" {
		w.add(`(t.name ILIKE $%[1]d OR t.provider ILIKE $%[1]d OR t.endpoint ILIKE $%[1]d OR a.name ILIKE $%[1]d)`,
			likePattern(f.Q))
	}
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*)`+targetFrom+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order, ok := targetSorts[f.Sort]
	if !ok {
		order = targetSorts[""]
	}
	limit, args := w.page(f.Page)
	rows, err := q.Query(ctx, targetSelect+w.sql()+` ORDER BY `+order+`, t.id`+limit, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Target{}
	for rows.Next() {
		t, err := scanTarget(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, t)
	}
	return out, total, rows.Err()
}

func getTarget(ctx context.Context, q db.Querier, id string) (Target, error) {
	t, err := scanTarget(q.QueryRow(ctx, targetSelect+` WHERE t.id = $1`, id))
	if db.IsNoRows(err) {
		return Target{}, httpx.NotFound("Backup target")
	}
	return t, err
}

// lockTarget loads the stored state of a target, locking the row so agent
// capacity updates cannot interleave with the edit.
func lockTarget(ctx context.Context, tx pgx.Tx, id string) (targetFields, error) {
	var f targetFields
	err := tx.QueryRow(ctx, `
		SELECT name, type, asset_id, location_id, provider, endpoint, capacity_source, mountpoint,
		       total_bytes, used_bytes, warn_threshold_pct, notes, capacity_updated_at
		  FROM backup_targets WHERE id = $1 FOR UPDATE`, id).
		Scan(&f.Name, &f.Type, &f.AssetID, &f.LocationID, &f.Provider, &f.Endpoint, &f.CapacitySource,
			&f.Mountpoint, &f.TotalBytes, &f.UsedBytes, &f.WarnThresholdPct, &f.Notes, &f.CapacityUpdatedAt)
	if db.IsNoRows(err) {
		return f, httpx.NotFound("Backup target")
	}
	return f, err
}

func insertTarget(ctx context.Context, q db.Querier, f *targetFields) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO backup_targets (name, type, asset_id, location_id, provider, endpoint, capacity_source,
		                            mountpoint, total_bytes, used_bytes, warn_threshold_pct, notes,
		                            capacity_updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id`,
		f.Name, f.Type, f.AssetID, f.LocationID, f.Provider, f.Endpoint, f.CapacitySource,
		f.Mountpoint, f.TotalBytes, f.UsedBytes, f.WarnThresholdPct, f.Notes, f.CapacityUpdatedAt).Scan(&id)
	return id, err
}

func updateTarget(ctx context.Context, q db.Querier, id string, f *targetFields) error {
	_, err := q.Exec(ctx, `
		UPDATE backup_targets SET name = $2, type = $3, asset_id = $4, location_id = $5, provider = $6,
		       endpoint = $7, capacity_source = $8, mountpoint = $9, total_bytes = $10, used_bytes = $11,
		       warn_threshold_pct = $12, notes = $13, capacity_updated_at = $14, updated_at = now()
		 WHERE id = $1`,
		id, f.Name, f.Type, f.AssetID, f.LocationID, f.Provider, f.Endpoint, f.CapacitySource,
		f.Mountpoint, f.TotalBytes, f.UsedBytes, f.WarnThresholdPct, f.Notes, f.CapacityUpdatedAt)
	return err
}

// deleteTarget deletes a target (its jobs cascade) and returns its name.
func deleteTarget(ctx context.Context, q db.Querier, id string) (string, error) {
	var name string
	err := q.QueryRow(ctx, `DELETE FROM backup_targets WHERE id = $1 RETURNING name`, id).Scan(&name)
	if db.IsNoRows(err) {
		return "", httpx.NotFound("Backup target")
	}
	return name, err
}
