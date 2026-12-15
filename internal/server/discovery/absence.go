package discovery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// missingGrace is how long a guest must stay absent from its node's complete
// guest list before it is marked missing.
//
// A live migration moves a guest between two nodes that report on their own
// schedules (agents check for inventory changes every 60 s; the integration
// applies one node after the other). When the source reports first, the
// guest is still placed under it: marking it missing at once would raise a
// false DOWN, then UP when the destination adopts it. The grace outlasts the
// destination's next inventory; a guest that is really gone is marked
// missing on the first inventory of its node after the grace (at most one
// full inventory interval, 300 s, later).
const missingGrace = 3 * time.Minute

// markAbsentGuests handles the discovered guests of the parent absent from a
// complete guest list: their absence is timestamped on first sight, and
// those absent for longer than missingGrace are marked missing.
func markAbsentGuests(ctx context.Context, tx pgx.Tx, parentID string, present []string, cs *changeSet) error {
	present = nonNil(present)
	// absent_since is bookkeeping: it does not bump updated_at nor publish.
	if _, err := tx.Exec(ctx, `
		UPDATE assets SET absent_since = now()
		WHERE parent_id = $1 AND kind = 'vm' AND source = 'proxmox' AND external_ref IS NOT NULL
		  AND absent_since IS NULL AND discovered_state <> 'missing'
		  AND NOT (external_ref = ANY($2::text[]))`, parentID, present); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		UPDATE assets SET discovered_state = 'missing', updated_at = now()
		WHERE parent_id = $1 AND kind = 'vm' AND source = 'proxmox' AND external_ref IS NOT NULL
		  AND discovered_state <> 'missing' AND NOT (external_ref = ANY($2::text[]))
		  AND absent_since <= now() - make_interval(secs => $3)
		RETURNING id`, parentID, present, missingGrace.Seconds())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		cs.update(id, "vm")
	}
	return rows.Err()
}

// clearAbsence ends the grace period of guests reported again (by their node,
// or by the node they migrated to).
func clearAbsence(ctx context.Context, tx pgx.Tx, ids map[string]string) error {
	if len(ids) == 0 {
		return nil
	}
	list := make([]string, 0, len(ids))
	for _, id := range ids {
		list = append(list, id)
	}
	_, err := tx.Exec(ctx, `
		UPDATE assets SET absent_since = NULL
		WHERE id = ANY($1::uuid[]) AND absent_since IS NOT NULL`, list)
	return err
}
