package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

const jobFrom = `
	  FROM backup_jobs j
	  JOIN backup_targets t ON t.id = j.target_id
	  LEFT JOIN assets a ON a.id = j.asset_id`

const jobSelect = `
	SELECT j.id, j.name, j.schedule, j.retention, j.enabled, j.last_run_at, j.last_status,
	       j.last_size_bytes, j.last_message, j.notes, j.created_at, j.updated_at,
	       t.id, t.name, a.id, a.kind, a.name, a.status` + jobFrom

func scanJob(row pgx.Row) (Job, error) {
	var x Job
	var asset assetRefCols
	dest := []any{&x.ID, &x.Name, &x.Schedule, &x.Retention, &x.Enabled, &x.LastRunAt, &x.LastStatus,
		&x.LastSizeBytes, &x.LastMessage, &x.Notes, &x.CreatedAt, &x.UpdatedAt, &x.Target.ID, &x.Target.Name}
	dest = append(dest, asset.dest()...)
	if err := row.Scan(dest...); err != nil {
		return Job{}, err
	}
	x.Asset = asset.ref()
	x.LastRunAt = utcPtr(x.LastRunAt)
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return x, nil
}

// jobFilter holds the GET /backups/jobs query.
type jobFilter struct {
	TargetID string
	AssetID  string
	Status   string
	Page     httpx.Page
}

func listJobs(ctx context.Context, q db.Querier, f jobFilter) ([]Job, int, error) {
	w := &where{}
	if f.TargetID != "" {
		w.add(`j.target_id = $%d`, f.TargetID)
	}
	if f.AssetID != "" {
		w.add(`j.asset_id = $%d`, f.AssetID)
	}
	if f.Status != "" {
		w.add(`j.last_status = $%d`, f.Status)
	}
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*)`+jobFrom+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, args := w.page(f.Page)
	rows, err := q.Query(ctx, jobSelect+w.sql()+` ORDER BY lower(j.name), lower(t.name), j.id`+limit, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		x, err := scanJob(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

func getJob(ctx context.Context, q db.Querier, id string) (Job, error) {
	x, err := scanJob(q.QueryRow(ctx, jobSelect+` WHERE j.id = $1`, id))
	if db.IsNoRows(err) {
		return Job{}, httpx.NotFound("Backup job")
	}
	return x, err
}

// lockJob loads the editable state of a job, locking the row until the end
// of tx.
func lockJob(ctx context.Context, tx pgx.Tx, id string) (jobFields, error) {
	var f jobFields
	err := tx.QueryRow(ctx, `
		SELECT target_id, asset_id, name, schedule, retention, enabled, notes
		  FROM backup_jobs WHERE id = $1 FOR UPDATE`, id).
		Scan(&f.TargetID, &f.AssetID, &f.Name, &f.Schedule, &f.Retention, &f.Enabled, &f.Notes)
	if db.IsNoRows(err) {
		return f, httpx.NotFound("Backup job")
	}
	return f, err
}

func insertJob(ctx context.Context, q db.Querier, f *jobFields) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO backup_jobs (target_id, asset_id, name, schedule, retention, enabled, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`, f.TargetID, f.AssetID, f.Name, f.Schedule, f.Retention, f.Enabled, f.Notes).Scan(&id)
	return id, err
}

func updateJob(ctx context.Context, q db.Querier, id string, f *jobFields) error {
	_, err := q.Exec(ctx, `
		UPDATE backup_jobs SET target_id = $2, asset_id = $3, name = $4, schedule = $5, retention = $6,
		       enabled = $7, notes = $8, updated_at = now()
		 WHERE id = $1`, id, f.TargetID, f.AssetID, f.Name, f.Schedule, f.Retention, f.Enabled, f.Notes)
	return err
}

// recordJobReport stores the outcome of a run; 404 when the job is gone.
func recordJobReport(ctx context.Context, q db.Querier, id string, r *jobReport) error {
	tag, err := q.Exec(ctx, `
		UPDATE backup_jobs SET last_run_at = $2, last_status = $3, last_size_bytes = $4,
		       last_message = $5, updated_at = now()
		 WHERE id = $1`, id, r.FinishedAt, r.Status, r.SizeBytes, r.Message)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Backup job")
	}
	return nil
}

// deleteJob deletes a job and returns its name.
func deleteJob(ctx context.Context, q db.Querier, id string) (string, error) {
	var name string
	err := q.QueryRow(ctx, `DELETE FROM backup_jobs WHERE id = $1 RETURNING name`, id).Scan(&name)
	if db.IsNoRows(err) {
		return "", httpx.NotFound("Backup job")
	}
	return name, err
}
