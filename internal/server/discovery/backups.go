package discovery

import (
	"context"
	"path"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/pkg/protocol"
)

// normMount compares mountpoints regardless of trailing slashes or "./..".
func normMount(mp string) string {
	if mp == "" {
		return ""
	}
	return path.Clean(mp)
}

// backupCapacity is the measured capacity of one agent-measured target.
type backupCapacity struct {
	ID    string `json:"id"`
	Total int64  `json:"total"`
	Used  int64  `json:"used"`
}

// matchBackupTargets pairs targets (id -> configured mountpoint) with the
// reported filesystem mounted there. Targets without a match are left alone:
// their last measured capacity stays visible with its capacity_updated_at.
func matchBackupTargets(targets map[string]string, list []protocol.Filesystem) []backupCapacity {
	byMount := make(map[string]protocol.Filesystem, len(list))
	for _, f := range list {
		mp := normMount(f.Mountpoint)
		if _, dup := byMount[mp]; mp != "" && !dup {
			byMount[mp] = f
		}
	}
	out := make([]backupCapacity, 0, len(targets))
	for id, mp := range targets {
		if f, ok := byMount[normMount(mp)]; ok {
			out = append(out, backupCapacity{ID: id, Total: i64(f.Total), Used: i64(f.Used)})
		}
	}
	return out
}

// updateBackupTargets copies the capacity of the filesystems backing the
// reporting asset's agent-measured backup targets (§6 step 7).
func updateBackupTargets(ctx context.Context, tx pgx.Tx, assetID string, list []protocol.Filesystem) error {
	rows, err := tx.Query(ctx, `
		SELECT id, mountpoint FROM backup_targets
		WHERE asset_id = $1 AND capacity_source = 'agent'`, assetID)
	if err != nil {
		return err
	}
	targets := map[string]string{}
	for rows.Next() {
		var id, mp string
		if err := rows.Scan(&id, &mp); err != nil {
			rows.Close()
			return err
		}
		targets[id] = mp
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	matched := matchBackupTargets(targets, list)
	if len(matched) == 0 {
		return nil
	}
	payload, err := jsonParam(matched)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE backup_targets AS b SET total_bytes = x.total, used_bytes = x.used, capacity_updated_at = now()
		FROM jsonb_to_recordset($1::jsonb) AS x(id uuid, total bigint, used bigint)
		WHERE b.id = x.id`, payload)
	return err
}
