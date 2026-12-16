package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// tombstonedRefs returns which of refs belong to discovered entities the
// user deleted from the inventory UI (recorded in deleted_discovered_assets):
// a tombstoned reference is never re-created by a later inventory report.
// Tombstones only block creation; they are not consulted for assets that
// already exist.
func tombstonedRefs(ctx context.Context, tx pgx.Tx, refs []string) (map[string]bool, error) {
	out := make(map[string]bool)
	if len(refs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT external_ref FROM deleted_discovered_assets
		WHERE external_ref = ANY($1::text[])`, refs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			return nil, err
		}
		out[ref] = true
	}
	return out, rows.Err()
}
