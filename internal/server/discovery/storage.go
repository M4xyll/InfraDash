package discovery

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/pkg/protocol"
	"github.com/M4xyll/InfraDash/pkg/proxmox"
)

// poolTypes are the storage_pools.type values accepted by the schema.
var poolTypes = map[string]bool{
	"local": true, "dir": true, "lvm": true, "lvm-thin": true, "zfs": true, "ceph": true, "nfs": true,
	"cifs": true, "iscsi": true, "btrfs": true, "san": true, "nas": true, "pbs": true, "other": true,
}

// poolType normalises a reported type onto the schema's allow-list (raw
// Proxmox plugin names are mapped, anything else becomes "other") so a new
// storage plugin can never violate the CHECK constraint.
func poolType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	if poolTypes[t] {
		return t
	}
	return proxmox.StoragePoolType(t)
}

// poolSource is the source of a discovered pool: Proxmox refs come from the
// Proxmox API (agent or integration), everything else from the agent.
func poolSource(ref string) string {
	if strings.HasPrefix(ref, "pve:") {
		return SourceProxmox
	}
	return SourceAgent
}

// isSharedProxmoxRef tells whether a pool is a cluster-wide Proxmox storage,
// stored once without owner (asset_id NULL) and never auto-deleted since no
// single node is authoritative for it.
func isSharedProxmoxRef(ref string, shared bool) bool {
	return strings.HasPrefix(ref, "pve:") && (shared || strings.Contains(ref, ":storage:shared:"))
}

// poolRow is one storage_pools row in a jsonb_to_recordset batch.
type poolRow struct {
	Ref        string   `json:"ref"`
	AssetID    *string  `json:"asset_id"`
	LocationID *string  `json:"location_id"`
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Total      int64    `json:"total"`
	Used       int64    `json:"used"`
	Shared     bool     `json:"shared"`
	Content    []string `json:"content"`
	Enabled    bool     `json:"enabled"`
	Source     string   `json:"source"`
}

// poolRows normalises the reported pools: Proxmox storages outside the
// reporter's bound identity dropped, references namespaced when they are
// host-local (zfs:...), duplicates collapsed, sorted by reference.
func poolRows(rep *reportingAsset, bind binding, list []protocol.StoragePool) []poolRow {
	out := make([]poolRow, 0, len(list))
	seen := map[string]bool{}
	for _, p := range list {
		raw := clean(p.ExternalRef, maxShortLen)
		if raw == "" || !bind.acceptsPool(raw) {
			continue
		}
		ref := protocol.NamespacedRef(rep.ID, raw)
		if seen[ref] {
			continue
		}
		seen[ref] = true
		row := poolRow{
			Ref: ref, LocationID: rep.LocationID, Name: clean(p.Name, maxNameLen), Type: poolType(p.Type),
			Total: i64(p.Total), Used: i64(p.Used), Shared: p.Shared, Enabled: p.Enabled,
			Content: make([]string, 0, len(p.Content)), Source: poolSource(ref),
		}
		if row.Name == "" {
			row.Name = clean(raw[strings.LastIndexByte(raw, ':')+1:], maxNameLen)
		}
		if row.Name == "" {
			row.Name = raw
		}
		for _, c := range p.Content {
			if c = clean(c, 64); c != "" {
				row.Content = append(row.Content, c)
			}
		}
		if isSharedProxmoxRef(ref, p.Shared) {
			row.Shared = true
		} else {
			id := rep.ID
			row.AssetID = &id
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	return out
}

// poolRowRefs returns the references of a batch of pool rows.
func poolRowRefs(rows []poolRow) []string {
	refs := make([]string, len(rows))
	for i, p := range rows {
		refs[i] = p.Ref
	}
	return refs
}

// reconcilePools upserts the reported pools and deletes the pools of this
// asset with one of the owned sources that disappeared (shared pools have no
// owner and are therefore never deleted here). Manual pools are never touched.
func reconcilePools(ctx context.Context, tx pgx.Tx, rep *reportingAsset, bind binding, list []protocol.StoragePool, owned []string) error {
	rows := poolRows(rep, bind, list)
	if dead, err := tombstonedRefs(ctx, tx, poolRowRefs(rows)); err != nil {
		return err
	} else if len(dead) > 0 {
		// Pools the user deleted from the storage UI stay deleted.
		kept := make([]poolRow, 0, len(rows))
		for _, p := range rows {
			if !dead[p.Ref] {
				kept = append(kept, p)
			}
		}
		rows = kept
	}
	refs := make([]string, len(rows))
	for i, p := range rows {
		refs[i] = p.Ref
	}
	if len(rows) > 0 {
		payload, err := jsonParam(rows)
		if err != nil {
			return err
		}
		// location_id is a user field: only set on creation.
		_, err = tx.Exec(ctx, `
			INSERT INTO storage_pools AS p (asset_id, location_id, name, type, total_bytes, used_bytes,
			                                shared, content, enabled, source, external_ref)
			SELECT x.asset_id, x.location_id, x.name, x.type, x.total, x.used, x.shared, x.content,
			       x.enabled, x.source, x.ref
			FROM jsonb_to_recordset($1::jsonb) AS x(ref text, asset_id uuid, location_id uuid, name text,
			     type text, total bigint, used bigint, shared boolean, content text[], enabled boolean, source text)
			ORDER BY x.ref
			ON CONFLICT (external_ref) WHERE external_ref IS NOT NULL DO UPDATE SET
				asset_id = EXCLUDED.asset_id, name = EXCLUDED.name, type = EXCLUDED.type,
				total_bytes = EXCLUDED.total_bytes, used_bytes = EXCLUDED.used_bytes, shared = EXCLUDED.shared,
				content = EXCLUDED.content, enabled = EXCLUDED.enabled, source = EXCLUDED.source, updated_at = now()
			WHERE p.source <> 'manual'
			  AND (p.asset_id, p.name, p.type, p.total_bytes, p.used_bytes, p.shared, p.content, p.enabled, p.source)
			      IS DISTINCT FROM
			      (EXCLUDED.asset_id, EXCLUDED.name, EXCLUDED.type, EXCLUDED.total_bytes, EXCLUDED.used_bytes,
			       EXCLUDED.shared, EXCLUDED.content, EXCLUDED.enabled, EXCLUDED.source)`, payload)
		if err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `
		DELETE FROM storage_pools
		WHERE asset_id = $1 AND source = ANY($3::text[]) AND external_ref IS NOT NULL
		  AND NOT (external_ref = ANY($2::text[]))`, rep.ID, refs, owned)
	return err
}
