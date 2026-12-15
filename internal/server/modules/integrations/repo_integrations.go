package integrations

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// repository holds the SQL of the module.
type repository struct {
	db *pgxpool.Pool
}

const integrationSelect = `
	SELECT id::text, type, name, config, secret_enc, enabled, sync_interval_seconds,
	       status, last_sync_at, last_error, created_at, updated_at
	  FROM integrations`

func scanIntegration(row pgx.Row) (integrationRow, error) {
	var x integrationRow
	err := row.Scan(&x.ID, &x.Type, &x.Name, &x.Config, &x.SecretEnc, &x.Enabled, &x.SyncIntervalSeconds,
		&x.Status, &x.LastSyncAt, &x.LastError, &x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return integrationRow{}, err
	}
	if x.Config == nil {
		x.Config = map[string]any{}
	}
	if x.LastSyncAt != nil {
		t := x.LastSyncAt.UTC()
		x.LastSyncAt = &t
	}
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return x, nil
}

func (r *repository) list(ctx context.Context) ([]integrationRow, error) {
	rows, err := r.db.Query(ctx, integrationSelect+` ORDER BY lower(name), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []integrationRow{}
	for rows.Next() {
		x, err := scanIntegration(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// getIntegration loads a row (locked FOR UPDATE when lock is true, which
// requires q to be a transaction). Missing rows yield a 404.
func getIntegration(ctx context.Context, q db.Querier, id string, lock bool) (integrationRow, error) {
	sql := integrationSelect + ` WHERE id = $1`
	if lock {
		sql += ` FOR UPDATE`
	}
	x, err := scanIntegration(q.QueryRow(ctx, sql, id))
	if db.IsNoRows(err) {
		return integrationRow{}, errIntegrationNotFound()
	}
	return x, err
}

func errIntegrationNotFound() error { return httpx.NotFound("Integration") }

func insertIntegration(ctx context.Context, q db.Querier, x *integrationRow) error {
	err := q.QueryRow(ctx, `
		INSERT INTO integrations (id, type, name, config, secret_enc, enabled, sync_interval_seconds, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING created_at, updated_at`,
		x.ID, x.Type, x.Name, x.Config, x.SecretEnc, x.Enabled, x.SyncIntervalSeconds, x.Status).
		Scan(&x.CreatedAt, &x.UpdatedAt)
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return err
}

// updateIntegration writes the user-editable fields and the status they
// imply. updated_at doubles as the version checked by recordRunResult.
func updateIntegration(ctx context.Context, q db.Querier, x *integrationRow) error {
	defer func() { x.UpdatedAt = x.UpdatedAt.UTC() }()
	return q.QueryRow(ctx, `
		UPDATE integrations
		   SET name = $2, config = $3, secret_enc = $4, enabled = $5, sync_interval_seconds = $6,
		       status = $7, last_error = $8, updated_at = clock_timestamp()
		 WHERE id = $1
		RETURNING updated_at`,
		x.ID, x.Name, x.Config, x.SecretEnc, x.Enabled, x.SyncIntervalSeconds, x.Status, x.LastError).
		Scan(&x.UpdatedAt)
}

func deleteIntegration(ctx context.Context, q db.Querier, id string) (integrationRow, error) {
	var x integrationRow
	err := q.QueryRow(ctx, `DELETE FROM integrations WHERE id = $1 RETURNING id::text, type, name`, id).
		Scan(&x.ID, &x.Type, &x.Name)
	if db.IsNoRows(err) {
		return x, errIntegrationNotFound()
	}
	return x, err
}

// runResult is the outcome of a test or sync to persist.
type runResult struct {
	Status    string // statusOK | statusError
	LastError string
	Synced    bool // a successful sync: last_sync_at = now
}

// recordRunResult stores a run outcome, unless the integration was edited
// since the run loaded it (version = updated_at): the edit reset the status
// and the scheduler re-runs it with the new settings. A disabled integration
// keeps its "disabled" status. Returns whether the row was updated.
func (r *repository) recordRunResult(ctx context.Context, id string, version time.Time, res runResult) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE integrations
		   SET status = CASE WHEN enabled THEN $3 ELSE 'disabled' END,
		       last_error = $4,
		       last_sync_at = CASE WHEN $5 THEN now() ELSE last_sync_at END
		 WHERE id = $1 AND updated_at = $2`,
		id, version, res.Status, res.LastError, res.Synced)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// scheduleRow is what the scheduler needs to know about an integration.
type scheduleRow struct {
	ID       string
	Type     string
	Interval int
	Version  time.Time
}

func (r *repository) listEnabled(ctx context.Context) ([]scheduleRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, type, sync_interval_seconds, updated_at
		  FROM integrations WHERE enabled ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []scheduleRow{}
	for rows.Next() {
		var x scheduleRow
		if err := rows.Scan(&x.ID, &x.Type, &x.Interval, &x.Version); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// listIDsOfType returns the ids of every integration of a type.
func (r *repository) listIDsOfType(ctx context.Context, typ string) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT id::text FROM integrations WHERE type = $1`, typ)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// assetHasActiveAgent reports whether an asset is monitored by an active
// agent (its host facts are then more precise than the Proxmox API's).
func (r *repository) assetHasActiveAgent(ctx context.Context, assetID string) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM agents WHERE asset_id = $1 AND status = 'active')`, assetID).Scan(&ok)
	return ok, err
}
