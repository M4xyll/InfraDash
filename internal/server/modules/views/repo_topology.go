package views

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
)

// primaryIPSQL selects, per asset, the address shown as its primary IP
// (docs/api.md §3): the primary (or first) assigned IPv4, else IPv6.
// family() sorts IPv4 (4) before IPv6 (6).
const primaryIPSQL = `
	SELECT DISTINCT ON (asset_id) asset_id, host(address) AS ip
	FROM ip_addresses
	WHERE asset_id IS NOT NULL AND status = 'assigned'
	ORDER BY asset_id, family(address), is_primary DESC, address`

// graphAssetsSQL loads every asset with its decorations in one pass: children
// count, agent presence/online state and primary IP come from set-based joins,
// never per-row subqueries. $1 = include containers.
var graphAssetsSQL = `
	SELECT a.id, a.kind, a.subtype, a.parent_id, a.location_id, a.name, a.hostname, a.image,
	       a.tags, a.status, a.bandwidth_capacity_mbps::bigint, COALESCE(cc.n, 0)::int,
	       CASE WHEN ag.id IS NULL THEN NULL ELSE ` + db.AgentOnlineSQL("ag") + ` END,
	       pip.ip
	FROM assets a
	LEFT JOIN (SELECT parent_id, count(*) AS n FROM assets WHERE parent_id IS NOT NULL GROUP BY parent_id) cc
	       ON cc.parent_id = a.id
	LEFT JOIN agents ag ON ag.asset_id = a.id
	LEFT JOIN (` + primaryIPSQL + `) pip ON pip.asset_id = a.id
	WHERE $1 OR a.kind <> 'container'`

const (
	graphLocationsSQL = `SELECT id, name, kind, city, country_code FROM locations`
	graphTargetsSQL   = `
		SELECT id, name, type, provider, location_id, total_bytes, used_bytes FROM backup_targets`
	graphLinksSQL = `
		SELECT DISTINCT asset_id, target_id FROM backup_jobs WHERE asset_id IS NOT NULL`
	graphPoolsSQL = `
		SELECT id, name, type, asset_id, location_id, total_bytes, used_bytes FROM storage_pools`
	graphPoolLinksSQL = `
		SELECT DISTINCT al.asset_id, al.pool_id
		FROM storage_allocations al JOIN storage_pools p ON p.id = al.pool_id
		WHERE p.asset_id IS NULL AND al.asset_id IS NOT NULL`
)

// loadGraphInput loads the rows of the topology graph in a single batch (one
// round trip). Optional layers are only queried when included.
func loadGraphInput(ctx context.Context, q db.Querier, opts graphOptions) (graphInput, error) {
	var in graphInput
	b := &pgx.Batch{}
	b.Queue(graphAssetsSQL, opts.Containers).Query(func(rows pgx.Rows) error {
		var err error
		in.Assets, err = pgx.CollectRows(rows, scanGraphAsset)
		return err
	})
	b.Queue(graphLocationsSQL).Query(func(rows pgx.Rows) error {
		var err error
		in.Locations, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (graphLocation, error) {
			var l graphLocation
			err := r.Scan(&l.ID, &l.Name, &l.Kind, &l.City, &l.CountryCode)
			return l, err
		})
		return err
	})
	if opts.Backups {
		b.Queue(graphTargetsSQL).Query(func(rows pgx.Rows) error {
			var err error
			in.BackupTargets, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (graphBackupTarget, error) {
				var t graphBackupTarget
				err := r.Scan(&t.ID, &t.Name, &t.Type, &t.Provider, &t.LocationID, &t.TotalBytes, &t.UsedBytes)
				return t, err
			})
			return err
		})
		b.Queue(graphLinksSQL).Query(func(rows pgx.Rows) error {
			var err error
			in.BackupLinks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (graphBackupLink, error) {
				var l graphBackupLink
				err := r.Scan(&l.AssetID, &l.TargetID)
				return l, err
			})
			return err
		})
	}
	if opts.Storage {
		b.Queue(graphPoolsSQL).Query(func(rows pgx.Rows) error {
			var err error
			in.Pools, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (graphPool, error) {
				var p graphPool
				err := r.Scan(&p.ID, &p.Name, &p.Type, &p.AssetID, &p.LocationID, &p.TotalBytes, &p.UsedBytes)
				return p, err
			})
			return err
		})
		b.Queue(graphPoolLinksSQL).Query(func(rows pgx.Rows) error {
			var err error
			in.PoolLinks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (graphPoolLink, error) {
				var l graphPoolLink
				err := r.Scan(&l.AssetID, &l.PoolID)
				return l, err
			})
			return err
		})
	}
	if err := q.SendBatch(ctx, b).Close(); err != nil {
		return graphInput{}, err
	}
	return in, nil
}

func scanGraphAsset(r pgx.CollectableRow) (graphAsset, error) {
	var a graphAsset
	err := r.Scan(&a.ID, &a.Kind, &a.Subtype, &a.ParentID, &a.LocationID, &a.Name, &a.Hostname, &a.Image,
		&a.Tags, &a.Status, &a.CapacityMbps, &a.ChildrenCount, &a.AgentOnline, &a.PrimaryIP)
	return a, err
}
