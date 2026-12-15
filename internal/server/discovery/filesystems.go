package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/pkg/protocol"
)

// filesystemRow is one asset_filesystems row in a jsonb_to_recordset batch.
type filesystemRow struct {
	Mountpoint string `json:"mountpoint"`
	Device     string `json:"device"`
	FSType     string `json:"fstype"`
	Total      int64  `json:"total"`
	Used       int64  `json:"used"`
}

// filesystemRows normalises the reported filesystems (duplicate mountpoints
// collapsed, first wins: the mountpoint is the primary key).
func filesystemRows(list []protocol.Filesystem) []filesystemRow {
	out := make([]filesystemRow, 0, len(list))
	seen := map[string]bool{}
	for _, f := range list {
		mp := clean(f.Mountpoint, 1024)
		if mp == "" || seen[mp] {
			continue
		}
		seen[mp] = true
		out = append(out, filesystemRow{
			Mountpoint: mp, Device: clean(f.Device, 1024), FSType: clean(f.FSType, 64),
			Total: i64(f.Total), Used: i64(f.Used),
		})
	}
	return out
}

// localDiskTotal is the asset's disk_bytes: its local disk space by the rule
// the agent uses for the live disk_total metric (protocol.DiskTotals: network
// mounts skipped, each ZFS pool counted once), over the reported list with
// duplicate mountpoints collapsed (a hostile report cannot inflate it).
func localDiskTotal(list []protocol.Filesystem) uint64 {
	seen := map[string]bool{}
	uniq := make([]protocol.Filesystem, 0, len(list))
	for _, f := range list {
		if seen[f.Mountpoint] {
			continue
		}
		seen[f.Mountpoint] = true
		uniq = append(uniq, f)
	}
	_, total := protocol.DiskTotals(uniq)
	return total
}

// replaceFilesystems makes asset_filesystems mirror the reported list.
func replaceFilesystems(ctx context.Context, tx pgx.Tx, assetID string, list []protocol.Filesystem) error {
	rows := filesystemRows(list)
	payload, err := jsonParam(rows)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		_, err = tx.Exec(ctx, `
			INSERT INTO asset_filesystems (asset_id, mountpoint, device, fstype, total_bytes, used_bytes, updated_at)
			SELECT $1, x.mountpoint, x.device, x.fstype, x.total, x.used, now()
			FROM jsonb_to_recordset($2::jsonb) AS x(mountpoint text, device text, fstype text, total bigint, used bigint)
			ORDER BY x.mountpoint
			ON CONFLICT (asset_id, mountpoint) DO UPDATE SET
				device = EXCLUDED.device, fstype = EXCLUDED.fstype, total_bytes = EXCLUDED.total_bytes,
				used_bytes = EXCLUDED.used_bytes, updated_at = now()`, assetID, payload)
		if err != nil {
			return err
		}
	}
	mps := make([]string, len(rows))
	for i, r := range rows {
		mps[i] = r.Mountpoint
	}
	_, err = tx.Exec(ctx, `DELETE FROM asset_filesystems WHERE asset_id = $1 AND NOT (mountpoint = ANY($2::text[]))`, assetID, mps)
	return err
}
