package discovery

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// reportedContainers returns the containers with a Docker reference,
// deduplicated and sorted by reference (the lock order). References stay
// as reported ("docker:<id>"); desiredContainer namespaces them.
func reportedContainers(list []protocol.Container) []protocol.Container {
	out := make([]protocol.Container, 0, len(list))
	seen := map[string]bool{}
	for _, c := range list {
		c.ExternalRef = clean(c.ExternalRef, maxShortLen)
		if !strings.HasPrefix(c.ExternalRef, "docker:") || len(c.ExternalRef) == len("docker:") || seen[c.ExternalRef] {
			continue
		}
		seen[c.ExternalRef] = true
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExternalRef < out[j].ExternalRef })
	return out
}

// containerName strips Docker's leading "/" and falls back to the short id.
func containerName(c protocol.Container) string {
	name := clean(strings.TrimLeft(strings.TrimSpace(c.Name), "/"), maxNameLen)
	if name != "" {
		return name
	}
	id := strings.TrimPrefix(c.ExternalRef, "docker:")
	if c.ID != "" {
		id = clean(c.ID, maxShortLen)
	}
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}

// desiredContainer builds the asset a reported container should be stored
// as. Its reference is namespaced with the host's asset id: Docker ids are
// only unique per daemon, and a host must never take over (re-parent, then
// delete) another host's container by reporting its id.
func desiredContainer(rep *reportingAsset, c protocol.Container) childAsset {
	parent := rep.ID
	return childAsset{
		Ref: protocol.NamespacedRef(rep.ID, c.ExternalRef), Kind: "container", Subtype: "docker", Source: SourceAgent,
		ParentID: &parent, LocationID: rep.LocationID, Name: containerName(c),
		Image: clean(c.Image, maxImageLen), State: clean(c.State, maxStateLen),
	}
}

// mergeContainer applies §6 step 4: name, image and state are runtime facts
// of a container (renames and image upgrades are common), except on a
// manual asset where they only fill empty fields.
func mergeContainer(cur, want childAsset) childAsset {
	next := cur
	next.ParentID = want.ParentID
	if want.State != "" {
		next.State = want.State
	}
	overwrite := cur.Source != sourceManual
	next.Name = mergeStr(cur.Name, want.Name, overwrite)
	next.Image = mergeStr(cur.Image, want.Image, overwrite)
	return next
}

// reconcileContainers upserts the reported containers and deletes the
// discovered containers of this parent that disappeared (containers are
// ephemeral: keeping them would flood the inventory).
func (r *Reconciler) reconcileContainers(ctx context.Context, tx pgx.Tx, rep *reportingAsset, inv *protocol.Inventory, cs *changeSet) error {
	list := reportedContainers(inv.Containers)
	want := make([]childAsset, len(list))
	refs := make([]string, len(list))
	for i, c := range list {
		want[i] = desiredContainer(rep, c)
		refs[i] = want[i].Ref
	}
	// Namespacing preserves the order of the reported references.
	current, err := loadChildren(ctx, tx, refs)
	if err != nil {
		return err
	}
	dead, err := tombstonedRefs(ctx, tx, refs)
	if err != nil {
		return err
	}
	desired := make([]childAsset, 0, len(list))
	present := make([]string, 0, len(list))
	for _, w := range want {
		if dead[w.Ref] {
			// Deleted by the user from the inventory UI: stay deleted.
			continue
		}
		if cur, ok := current[w.Ref]; ok && (cur.Kind != "container" || !eqPtr(cur.ParentID, w.ParentID)) {
			r.log.Warn("discovery: container reference held by an incompatible asset, skipped",
				"asset_id", rep.ID, "external_ref", w.Ref, "holder_id", cur.ID)
			continue
		}
		desired = append(desired, w)
		present = append(present, w.Ref)
	}
	if _, err := upsertChildren(ctx, tx, desired, current, mergeContainer, cs); err != nil {
		return err
	}
	return deleteAbsentContainers(ctx, tx, rep.ID, present, cs)
}

func deleteAbsentContainers(ctx context.Context, tx pgx.Tx, parentID string, present []string, cs *changeSet) error {
	rows, err := tx.Query(ctx, `
		DELETE FROM assets
		WHERE parent_id = $1 AND kind = 'container' AND source = 'agent' AND external_ref IS NOT NULL
		  AND NOT (external_ref = ANY($2::text[]))
		RETURNING id`, parentID, nonNil(present))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		cs.delete(id, "container")
	}
	return rows.Err()
}
