package discovery

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/pkg/protocol"
)

const sourceManual = "manual"

// hostFacts are the reporting asset's columns maintained from HostInfo
// (agent-protocol.md §6 step 1).
type hostFacts struct {
	Hostname    string
	OS          string
	CPUModel    string
	CPUCores    *int
	MemoryBytes *int64
	DiskBytes   *int64
	Hypervisor  string
	ExternalRef *string
}

func (f hostFacts) equal(o hostFacts) bool {
	return f.Hostname == o.Hostname && f.OS == o.OS && f.CPUModel == o.CPUModel &&
		eqPtr(f.CPUCores, o.CPUCores) && eqPtr(f.MemoryBytes, o.MemoryBytes) &&
		eqPtr(f.DiskBytes, o.DiskBytes) && f.Hypervisor == o.Hypervisor &&
		eqPtr(f.ExternalRef, o.ExternalRef)
}

// reportingAsset is the locked row of the asset an inventory is reported for.
type reportingAsset struct {
	ID         string
	Kind       string
	Source     string
	ParentID   *string
	LocationID *string
	Facts      hostFacts
}

// lockReportingAsset loads and locks the reporting asset. The lock
// serialises concurrent inventories of the same asset (agent + agentless
// integration on one Proxmox node). NO KEY UPDATE does not conflict with the
// KEY SHARE locks taken by foreign keys, so metric inserts are not blocked.
func lockReportingAsset(ctx context.Context, tx pgx.Tx, id string) (*reportingAsset, error) {
	var a reportingAsset
	err := tx.QueryRow(ctx, `
		SELECT id, kind, source, parent_id, location_id, hostname, os, cpu_model,
		       cpu_cores, memory_bytes, disk_bytes, hypervisor, external_ref
		FROM assets WHERE id = $1 FOR NO KEY UPDATE`, id).Scan(
		&a.ID, &a.Kind, &a.Source, &a.ParentID, &a.LocationID, &a.Facts.Hostname, &a.Facts.OS,
		&a.Facts.CPUModel, &a.Facts.CPUCores, &a.Facts.MemoryBytes, &a.Facts.DiskBytes,
		&a.Facts.Hypervisor, &a.Facts.ExternalRef)
	if db.IsNoRows(err) {
		return nil, ErrAssetNotFound
	}
	return &a, err
}

// reportedOS renders "platform platform_version", falling back to the OS
// family ("linux") when the platform is unknown.
func reportedOS(h protocol.HostInfo) string {
	os := clean(strings.TrimSpace(h.Platform+" "+h.PlatformVersion), maxShortLen)
	if os == "" {
		os = clean(h.OS, maxShortLen)
	}
	return os
}

// proxmoxNodeRef returns the node reference of a Proxmox inventory ("" when
// the host is not a Proxmox node or the identity is incomplete).
func proxmoxNodeRef(inv *protocol.Inventory) string {
	if !strings.EqualFold(strings.TrimSpace(inv.Hypervisor), "proxmox") || inv.Proxmox == nil {
		return ""
	}
	cluster, node := strings.TrimSpace(inv.Proxmox.ClusterID), strings.TrimSpace(inv.Proxmox.Node)
	if cluster == "" || node == "" {
		return ""
	}
	return clean(protocol.ProxmoxNodeRef(cluster, node), maxShortLen)
}

// mergeHostFacts applies §6 step 1. Values are overwritten only on discovered
// assets; on manual assets they only fill empty fields, so user-entered data
// is never replaced. Unknown reported values (empty/0) never erase anything.
// withDisk is false when filesystems are skipped: disk_bytes derives from them.
func mergeHostFacts(cur hostFacts, source string, inv *protocol.Inventory, withDisk bool) hostFacts {
	overwrite := source != sourceManual
	h := inv.Host
	next := cur
	next.Hostname = mergeStr(cur.Hostname, clean(h.Hostname, maxShortLen), overwrite)
	next.OS = mergeStr(cur.OS, reportedOS(h), overwrite)
	next.CPUModel = mergeStr(cur.CPUModel, clean(h.CPUModel, maxShortLen), overwrite)
	cores := h.CPUThreads
	if cores <= 0 {
		cores = h.CPUCores
	}
	next.CPUCores = mergePtr(cur.CPUCores, optInt(cores), overwrite)
	next.MemoryBytes = mergePtr(cur.MemoryBytes, optI64(h.MemoryTotal), overwrite)
	if withDisk && len(inv.Filesystems) > 0 {
		next.DiskBytes = mergePtr(cur.DiskBytes, optI64(localDiskTotal(inv.Filesystems)), overwrite)
	}
	// The hypervisor is a detected fact, not a user classification: a node
	// running Proxmox is marked as such (EnsureProxmoxNode does the same).
	if ref := proxmoxNodeRef(inv); ref != "" {
		next.Hypervisor = "proxmox"
		if cur.ExternalRef == nil {
			next.ExternalRef = &ref
		}
	} else if strings.EqualFold(strings.TrimSpace(inv.Hypervisor), "proxmox") {
		next.Hypervisor = "proxmox"
	}
	return next
}

// applyHostFacts writes the merged facts of the reporting asset and reports
// whether the row changed.
func (r *Reconciler) applyHostFacts(ctx context.Context, tx pgx.Tx, rep *reportingAsset, inv *protocol.Inventory, opts ApplyOptions) (bool, error) {
	next := mergeHostFacts(rep.Facts, rep.Source, inv, !opts.SkipFilesystems)
	if next.equal(rep.Facts) {
		return false, nil
	}
	changed := false
	cur := rep.Facts
	next.ExternalRef, cur.ExternalRef = nil, nil
	if !next.equal(cur) {
		_, err := tx.Exec(ctx, `
			UPDATE assets SET hostname = $2, os = $3, cpu_model = $4, cpu_cores = $5,
			       memory_bytes = $6, disk_bytes = $7, hypervisor = $8, updated_at = now()
			WHERE id = $1`,
			rep.ID, next.Hostname, next.OS, next.CPUModel, next.CPUCores, next.MemoryBytes,
			next.DiskBytes, next.Hypervisor)
		if err != nil {
			return false, err
		}
		changed = true
	}
	// The first Proxmox identity a server reports binds it (trust on first
	// use, see reporterBinding); an in-guest agent (kind vm) is never a node.
	if ref := proxmoxNodeRef(inv); ref != "" && rep.Facts.ExternalRef == nil && rep.Kind == "server" {
		set, err := r.claimNodeRef(ctx, tx, rep.ID, ref)
		if err != nil {
			return false, err
		}
		if set {
			rep.Facts.ExternalRef = &ref
		}
		changed = changed || set
	}
	return changed, nil
}

// claimNodeRef sets the node reference on the reporting asset unless another
// asset already represents that node (typically one created earlier by the
// agentless integration). A savepoint confines a concurrent unique violation
// so it cannot abort the whole inventory.
func (r *Reconciler) claimNodeRef(ctx context.Context, tx pgx.Tx, assetID, ref string) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	tag, err := sp.Exec(ctx, `
		UPDATE assets SET external_ref = $2, updated_at = now()
		WHERE id = $1 AND external_ref IS NULL
		  AND NOT EXISTS (SELECT 1 FROM assets WHERE external_ref = $2)`, assetID, ref)
	if err != nil {
		_ = sp.Rollback(ctx)
		if db.IsUniqueViolation(err) {
			r.log.Info("discovery: proxmox node already represented by another asset", "asset_id", assetID, "node_ref", ref)
			return false, nil
		}
		return false, err
	}
	if err := sp.Commit(ctx); err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		// Logged at info: it repeats on every inventory until an operator
		// merges the two assets.
		r.log.Info("discovery: proxmox node already represented by another asset", "asset_id", assetID, "node_ref", ref)
		return false, nil
	}
	return true, nil
}

// ancestorIDs returns the ancestors of an asset. Guests matching one of them
// are never re-parented under it, which would create a cycle in the tree.
func ancestorIDs(ctx context.Context, tx pgx.Tx, rep *reportingAsset) (map[string]bool, error) {
	out := map[string]bool{}
	if rep.ParentID == nil {
		return out, nil
	}
	// UNION (not UNION ALL) terminates even if the tree already has a cycle.
	rows, err := tx.Query(ctx, `
		WITH RECURSIVE anc(id) AS (
			SELECT parent_id FROM assets WHERE id = $1 AND parent_id IS NOT NULL
			UNION
			SELECT a.parent_id FROM assets a JOIN anc ON a.id = anc.id WHERE a.parent_id IS NOT NULL
		)
		SELECT id FROM anc`, rep.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
