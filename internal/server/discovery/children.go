package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// childAsset is a discovered guest (kind vm) or container as stored, or as it
// should be stored. JSON tags name the columns of the bulk statements.
type childAsset struct {
	ID          string  `json:"id,omitempty"`
	Ref         string  `json:"ref"`
	Kind        string  `json:"kind"`
	Subtype     string  `json:"subtype"`
	Source      string  `json:"source"`
	ParentID    *string `json:"parent_id"`
	LocationID  *string `json:"location_id"`
	Name        string  `json:"name"`
	OS          string  `json:"os"`
	Image       string  `json:"image"`
	CPUCores    *int    `json:"cpu_cores"`
	MemoryBytes *int64  `json:"memory_bytes"`
	DiskBytes   *int64  `json:"disk_bytes"`
	State       string  `json:"state"`
	// HasAgent is true when an active agent runs inside the asset: that agent
	// is then authoritative for its hardware facts (see mergeGuest).
	HasAgent bool `json:"-"`
}

// sameRuntime compares the columns written by updateChildren.
func (a childAsset) sameRuntime(b childAsset) bool {
	return eqPtr(a.ParentID, b.ParentID) && a.Name == b.Name && a.OS == b.OS && a.Image == b.Image &&
		eqPtr(a.CPUCores, b.CPUCores) && eqPtr(a.MemoryBytes, b.MemoryBytes) &&
		eqPtr(a.DiskBytes, b.DiskBytes) && a.State == b.State
}

// loadChildren returns the existing assets carrying the given references,
// locked in reference order: concurrent reporters (agent + integration, or two
// nodes during a migration) then always lock rows in the same order.
func loadChildren(ctx context.Context, tx pgx.Tx, refs []string) (map[string]childAsset, error) {
	out := make(map[string]childAsset, len(refs))
	if len(refs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT a.id, a.external_ref, a.kind, a.subtype, a.source, a.parent_id, a.location_id, a.name,
		       a.os, a.image, a.cpu_cores, a.memory_bytes, a.disk_bytes, a.discovered_state,
		       EXISTS (SELECT 1 FROM agents ag WHERE ag.asset_id = a.id AND ag.status = 'active')
		FROM assets a
		WHERE a.external_ref = ANY($1::text[])
		ORDER BY a.external_ref
		FOR NO KEY UPDATE OF a`, refs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c childAsset
		if err := rows.Scan(&c.ID, &c.Ref, &c.Kind, &c.Subtype, &c.Source, &c.ParentID, &c.LocationID,
			&c.Name, &c.OS, &c.Image, &c.CPUCores, &c.MemoryBytes, &c.DiskBytes, &c.State, &c.HasAgent); err != nil {
			return nil, err
		}
		out[c.Ref] = c
	}
	return out, rows.Err()
}

// insertedChild is a row returned by insertChildren.
type insertedChild struct {
	ID       string
	Ref      string
	Inserted bool // false: a concurrent reporter created it first
}

// insertChildren creates new discovered assets. A concurrent reporter may
// have inserted the same reference after loadChildren ran: ON CONFLICT then
// only applies the placement and state (same kind only), and the row is
// reported as updated rather than created. Only guest references can
// conflict across reporters (container references are namespaced per host),
// and only reporters bound to the guest's cluster report it.
func insertChildren(ctx context.Context, tx pgx.Tx, list []childAsset) ([]insertedChild, error) {
	if len(list) == 0 {
		return nil, nil
	}
	payload, err := jsonParam(list)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		INSERT INTO assets AS a (kind, subtype, parent_id, location_id, name, os, image, cpu_cores,
		                         memory_bytes, disk_bytes, discovered_state, source, external_ref)
		SELECT x.kind, x.subtype, x.parent_id, x.location_id, x.name, x.os, x.image, x.cpu_cores,
		       x.memory_bytes, x.disk_bytes, x.state, x.source, x.ref
		FROM jsonb_to_recordset($1::jsonb) AS x(kind text, subtype text, parent_id uuid, location_id uuid,
		     name text, os text, image text, cpu_cores integer, memory_bytes bigint, disk_bytes bigint,
		     state text, source text, ref text)
		ORDER BY x.ref
		ON CONFLICT (external_ref) WHERE external_ref IS NOT NULL DO UPDATE SET
			parent_id = EXCLUDED.parent_id, discovered_state = EXCLUDED.discovered_state, absent_since = NULL,
			updated_at = now()
		WHERE a.kind = EXCLUDED.kind AND a.id <> EXCLUDED.parent_id
		RETURNING a.id, a.external_ref, (a.xmax = 0)`, payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]insertedChild, 0, len(list))
	for rows.Next() {
		var c insertedChild
		if err := rows.Scan(&c.ID, &c.Ref, &c.Inserted); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// updateChildren writes the runtime columns of already locked assets.
func updateChildren(ctx context.Context, tx pgx.Tx, list []childAsset) error {
	if len(list) == 0 {
		return nil
	}
	payload, err := jsonParam(list)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE assets AS a SET parent_id = x.parent_id, name = x.name, os = x.os, image = x.image,
		       cpu_cores = x.cpu_cores, memory_bytes = x.memory_bytes, disk_bytes = x.disk_bytes,
		       discovered_state = x.state, updated_at = now()
		FROM jsonb_to_recordset($1::jsonb) AS x(id uuid, parent_id uuid, name text, os text, image text,
		     cpu_cores integer, memory_bytes bigint, disk_bytes bigint, state text)
		WHERE a.id = x.id`, payload)
	return err
}

// upsertChildren applies the desired children (sorted by reference) given
// their current rows, records the changes and returns ref -> asset id for
// every desired child now stored.
func upsertChildren(ctx context.Context, tx pgx.Tx, desired []childAsset, current map[string]childAsset,
	merge func(cur, want childAsset) childAsset, cs *changeSet) (map[string]string, error) {
	ids := make(map[string]string, len(desired))
	var inserts, updates []childAsset
	for _, want := range desired {
		cur, ok := current[want.Ref]
		if !ok {
			inserts = append(inserts, want)
			continue
		}
		next := merge(cur, want)
		ids[want.Ref] = cur.ID
		if !next.sameRuntime(cur) {
			updates = append(updates, next)
			cs.update(cur.ID, cur.Kind)
		}
	}
	if err := updateChildren(ctx, tx, updates); err != nil {
		return nil, err
	}
	created, err := insertChildren(ctx, tx, inserts)
	if err != nil {
		return nil, err
	}
	kinds := make(map[string]string, len(inserts))
	for _, c := range inserts {
		kinds[c.Ref] = c.Kind
	}
	for _, c := range created {
		ids[c.Ref] = c.ID
		if c.Inserted {
			cs.create(c.ID, kinds[c.Ref])
		} else {
			cs.update(c.ID, kinds[c.Ref])
		}
	}
	return ids, nil
}
