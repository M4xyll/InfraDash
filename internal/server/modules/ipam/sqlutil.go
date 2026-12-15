package ipam

import (
	"context"
	"strconv"
	"strings"

	"github.com/infradash/infradash/internal/server/db"
)

// sqlArgs collects positional parameters while a query is assembled from
// static fragments: user input only ever travels as a parameter.
type sqlArgs struct{ args []any }

// add appends v and returns its placeholder ("$n").
func (a *sqlArgs) add(v any) string {
	a.args = append(a.args, v)
	return "$" + strconv.Itoa(len(a.args))
}

// whereClause joins conditions with AND ("" when there is none).
func whereClause(conds []string) string {
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conds, " AND ")
}

// escapeLike escapes LIKE/ILIKE wildcards (backslash is the default escape).
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// primaryLockNS is the advisory lock namespace (two-int4 key space) that
// serialises the "one primary per asset and family" rule per asset. The
// subnet link lock is shared with discovery and lives in the db package.
const primaryLockNS int32 = 0x49504d02 // "IPM\x02"

// lockLinksShared is taken by every address write: many may run together,
// but none while a subnet is created or deleted.
func lockLinksShared(ctx context.Context, q db.Querier) error {
	return db.LockIPAMLinksShared(ctx, q)
}

// lockLinksExclusive is taken by subnet creation and deletion, which re-link
// addresses.
func lockLinksExclusive(ctx context.Context, q db.Querier) error {
	return db.LockIPAMLinksExclusive(ctx, q)
}

// lockAssetPrimary serialises primary-address changes of one asset so the
// "unset the previous primary" step always sees the latest committed state.
func lockAssetPrimary(ctx context.Context, q db.Querier, assetID string) error {
	_, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2))`, primaryLockNS, assetID)
	return err
}
