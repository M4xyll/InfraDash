package discovery

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
)

// validNodeRef accepts "pve:<cluster_id>:node:<node>" references only.
func validNodeRef(ref string) bool {
	_, _, ok := parseNodeRef(ref)
	return ok && len(ref) <= maxShortLen
}

// nodeNameFromRef extracts the node name of a valid node reference.
func nodeNameFromRef(ref string) string {
	_, node, _ := parseNodeRef(ref)
	return node
}

func (r *Reconciler) ensureProxmoxNode(ctx context.Context, nodeRef, nodeName string) (string, error) {
	nodeRef = strings.TrimSpace(nodeRef)
	if !validNodeRef(nodeRef) {
		return "", fmt.Errorf("%w: invalid proxmox node reference", ErrInvalidArgument)
	}
	name := clean(nodeName, maxNameLen)
	if name == "" {
		name = clean(nodeNameFromRef(nodeRef), maxNameLen)
	}
	// Two syncs racing on the same node can make one of them hit the unique
	// external_ref index (match by name vs creation): retrying resolves to
	// the asset the winner committed.
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		var id string
		cs := newChangeSet()
		err = db.WithTx(ctx, r.db, func(tx pgx.Tx) error {
			var txErr error
			id, txErr = ensureNodeTx(ctx, tx, nodeRef, name, cs)
			return txErr
		})
		if err == nil {
			r.publish(cs)
			return id, nil
		}
		if !db.IsUniqueViolation(err) || ctx.Err() != nil {
			break
		}
	}
	return "", err
}

// ensureNodeTx resolves the node asset: by reference, else a unique unlinked
// server named like the node (which gets linked), else a new server.
func ensureNodeTx(ctx context.Context, tx pgx.Tx, ref, name string, cs *changeSet) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id FROM assets WHERE external_ref = $1`, ref).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !db.IsNoRows(err) {
		return "", err
	}

	candidates, err := nodeCandidates(ctx, tx, name)
	if err != nil {
		return "", err
	}
	if len(candidates) == 1 {
		id = candidates[0]
		if _, err := tx.Exec(ctx, `
			UPDATE assets SET external_ref = $2, hypervisor = 'proxmox', updated_at = now()
			WHERE id = $1`, id, ref); err != nil {
			return "", err
		}
		cs.update(id, "server")
		return id, nil
	}

	var inserted bool
	err = tx.QueryRow(ctx, `
		INSERT INTO assets AS a (kind, name, hostname, hypervisor, source, external_ref)
		VALUES ('server', $1, $1, 'proxmox', 'proxmox', $2)
		ON CONFLICT (external_ref) WHERE external_ref IS NOT NULL
		DO UPDATE SET external_ref = EXCLUDED.external_ref
		RETURNING a.id, (a.xmax = 0)`, name, ref).Scan(&id, &inserted)
	if err != nil {
		return "", err
	}
	if inserted {
		cs.create(id, "server")
	}
	return id, nil
}

// nodeCandidates returns (at most two) unlinked servers whose name or
// hostname equals the node name, case-insensitively. Locking them makes a
// concurrent sync re-check external_ref after this one commits.
func nodeCandidates(ctx context.Context, tx pgx.Tx, name string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT id FROM assets
		WHERE kind = 'server' AND external_ref IS NULL
		  AND (lower(name) = lower($1) OR lower(hostname) = lower($1))
		ORDER BY id LIMIT 2
		FOR NO KEY UPDATE`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
