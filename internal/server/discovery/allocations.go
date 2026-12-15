package discovery

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/pkg/protocol"
)

// allocationRow is one storage_allocations row in a jsonb_to_recordset batch.
type allocationRow struct {
	Ref     string `json:"ref"`
	PoolID  string `json:"pool_id"`
	AssetID string `json:"asset_id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Source  string `json:"source"`
}

// diskName is the allocation name: the volume without its storage prefix
// ("local-lvm:vm-101-disk-0" -> "vm-101-disk-0"), else the device slot.
func diskName(d protocol.GuestDisk) string {
	vol := clean(d.Volume, maxShortLen)
	if i := strings.IndexByte(vol, ':'); i >= 0 {
		vol = vol[i+1:]
	}
	if vol != "" {
		return vol
	}
	return clean(d.Name, maxShortLen)
}

// guestDisk is a reported disk with its namespaced references.
type guestDisk struct {
	GuestRef string
	Ref      string
	PoolRef  string
	Disk     protocol.GuestDisk
}

// reportedDisks lists the disks of the reported guests (deduplicated by disk
// reference, first wins), with storage references namespaced like pools.
// Disks or storages outside the reporter's bound identity are dropped: a
// reporter must not re-point another cluster's allocations or attach its
// guests to another node's local storage.
func reportedDisks(assetID string, bind binding, guests []protocol.Guest) []guestDisk {
	var out []guestDisk
	seen := map[string]bool{}
	for _, g := range guests {
		for _, d := range g.Disks {
			ref := clean(d.ExternalRef, maxShortLen)
			pool := clean(d.StorageRef, maxShortLen)
			if ref == "" || pool == "" || !bind.acceptsDisk(ref) || !bind.acceptsPool(pool) {
				continue
			}
			ref = protocol.NamespacedRef(assetID, ref)
			if seen[ref] {
				continue
			}
			seen[ref] = true
			out = append(out, guestDisk{GuestRef: g.ExternalRef, Ref: ref, PoolRef: protocol.NamespacedRef(assetID, pool), Disk: d})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	return out
}

// reconcileAllocations upserts guest disks as allocations (pool by storage
// reference, asset by guest reference; disks whose pool or guest is unknown
// are skipped) and deletes the discovered allocations of the covered guests
// that disappeared. Covered guests are the reported (accepted) ones placed
// under this asset, plus, when the guest list is complete, the guests under
// it marked missing (a missing guest no longer has disks; one still within
// its absence grace period, possibly migrating, keeps them).
func reconcileAllocations(ctx context.Context, tx pgx.Tx, rep *reportingAsset, bind binding, guests []protocol.Guest, complete bool) error {
	refs := make([]string, len(guests))
	for i, g := range guests {
		refs[i] = g.ExternalRef
	}
	guestIDs, err := guestIDsUnder(ctx, tx, rep.ID, refs)
	if err != nil {
		return err
	}
	disks := reportedDisks(rep.ID, bind, guests)
	poolIDs, err := poolIDsByRef(ctx, tx, disks)
	if err != nil {
		return err
	}
	rows := make([]allocationRow, 0, len(disks))
	keep := make([]string, 0, len(disks))
	for _, d := range disks {
		assetID, okA := guestIDs[d.GuestRef]
		poolID, okP := poolIDs[d.PoolRef]
		if !okA || !okP {
			continue
		}
		rows = append(rows, allocationRow{
			Ref: d.Ref, PoolID: poolID, AssetID: assetID, Name: diskName(d.Disk),
			Size: i64(d.Disk.SizeBytes), Source: poolSource(d.Ref),
		})
		keep = append(keep, d.Ref)
	}
	if err := upsertAllocations(ctx, tx, rows); err != nil {
		return err
	}
	scope := make([]string, 0, len(guestIDs))
	for _, id := range guestIDs {
		scope = append(scope, id)
	}
	_, err = tx.Exec(ctx, `
		DELETE FROM storage_allocations
		WHERE source <> 'manual' AND external_ref IS NOT NULL AND NOT (external_ref = ANY($2::text[]))
		  AND (asset_id = ANY($1::uuid[])
		       OR ($3 AND asset_id IN (SELECT id FROM assets
		                               WHERE parent_id = $4 AND kind = 'vm' AND discovered_state = 'missing')))`,
		scope, keep, complete, rep.ID)
	return err
}

// poolIDsByRef resolves the pools referenced by the disks, including pools
// not part of this inventory (e.g. a shared storage reported by another node).
func poolIDsByRef(ctx context.Context, tx pgx.Tx, disks []guestDisk) (map[string]string, error) {
	out := map[string]string{}
	if len(disks) == 0 {
		return out, nil
	}
	refs := make([]string, 0, len(disks))
	for _, d := range disks {
		refs = append(refs, d.PoolRef)
	}
	rows, err := tx.Query(ctx, `SELECT id, external_ref FROM storage_pools WHERE external_ref = ANY($1::text[])`, refs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, ref string
		if err := rows.Scan(&id, &ref); err != nil {
			return nil, err
		}
		out[ref] = id
	}
	return out, rows.Err()
}

func upsertAllocations(ctx context.Context, tx pgx.Tx, rows []allocationRow) error {
	if len(rows) == 0 {
		return nil
	}
	payload, err := jsonParam(rows)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO storage_allocations AS s (pool_id, asset_id, name, size_bytes, source, external_ref)
		SELECT x.pool_id, x.asset_id, x.name, x.size, x.source, x.ref
		FROM jsonb_to_recordset($1::jsonb) AS x(ref text, pool_id uuid, asset_id uuid, name text, size bigint, source text)
		ORDER BY x.ref
		ON CONFLICT (external_ref) WHERE external_ref IS NOT NULL DO UPDATE SET
			pool_id = EXCLUDED.pool_id, asset_id = EXCLUDED.asset_id, name = EXCLUDED.name,
			size_bytes = EXCLUDED.size_bytes, source = EXCLUDED.source, updated_at = now()
		WHERE s.source <> 'manual'
		  AND (s.pool_id, s.asset_id, s.name, s.size_bytes, s.source)
		      IS DISTINCT FROM (EXCLUDED.pool_id, EXCLUDED.asset_id, EXCLUDED.name, EXCLUDED.size_bytes, EXCLUDED.source)`,
		payload)
	return err
}
