package inventory

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// Lock ordering. Every writer locks along the hierarchy top-down: the
// ancestors FOR SHARE from the root, then the row it writes. A server
// location change (server FOR UPDATE, then its descendants) follows the same
// order, so concurrent writers on one subtree queue instead of deadlocking,
// and a child never inherits a location that is being changed.
//
// The chain is read before it is locked, so it may be stale by the time the
// locks are granted. Each attempt therefore runs in a savepoint: a stale
// attempt is rolled back, which releases the row locks it took, and retried.
// Keeping them would hold a lower row while waiting for an upper one, the
// exact inversion the ordering exists to prevent.

const maxLockAttempts = 5

func errHierarchyChanged() *httpx.Error {
	return httpx.Conflict("The asset hierarchy changed concurrently, please retry")
}

// lockAttempt runs fn in a savepoint, rolled back when fn reports a stale
// read (retry) or fails, released otherwise.
func lockAttempt(ctx context.Context, tx pgx.Tx, fn func(sp pgx.Tx) (retry bool, err error)) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	retry, err := fn(sp)
	if err != nil || retry {
		if rbErr := sp.Rollback(ctx); rbErr != nil && err == nil {
			err = rbErr
		}
		return retry, err
	}
	return false, sp.Commit(ctx)
}

// ancestorChain returns id and its ancestors, root first (empty when id does
// not exist).
func ancestorChain(ctx context.Context, q db.Querier, id string) ([]string, error) {
	rows, err := q.Query(ctx, ancestorsCTE+` SELECT id FROM up ORDER BY depth DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// shareLockChain locks chain FOR SHARE in order and reports whether every
// row still exists.
func shareLockChain(ctx context.Context, q db.Querier, chain []string) (bool, error) {
	for _, id := range chain {
		tag, err := q.Exec(ctx, `SELECT 1 FROM assets WHERE id = $1 FOR SHARE`, id)
		if err != nil {
			return false, err
		}
		if tag.RowsAffected() == 0 {
			return false, nil
		}
	}
	return true, nil
}

// lockChain locks id and its ancestors FOR SHARE, root first, and returns the
// chain (empty when id does not exist).
func lockChain(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	for range maxLockAttempts {
		var chain []string
		retry, err := lockAttempt(ctx, tx, func(sp pgx.Tx) (bool, error) {
			var err error
			if chain, err = ancestorChain(ctx, sp, id); err != nil || len(chain) == 0 {
				return false, err
			}
			ok, err := shareLockChain(ctx, sp, chain)
			if err != nil || !ok {
				return true, err
			}
			again, err := ancestorChain(ctx, sp, id)
			return !slices.Equal(chain, again), err
		})
		if err != nil {
			return nil, err
		}
		if !retry {
			return chain, nil
		}
	}
	return nil, errHierarchyChanged()
}

// lockAssetTopDown locks the ancestors of id FOR SHARE (root first), then the
// asset FOR UPDATE, and returns its stored state; 404 when missing.
func lockAssetTopDown(ctx context.Context, tx pgx.Tx, id string) (assetState, error) {
	for range maxLockAttempts {
		var st assetState
		retry, err := lockAttempt(ctx, tx, func(sp pgx.Tx) (bool, error) {
			chain, err := ancestorChain(ctx, sp, id)
			if err != nil {
				return false, err
			}
			if len(chain) == 0 {
				return false, errAssetNotFound()
			}
			ancestors := chain[:len(chain)-1]
			ok, err := shareLockChain(ctx, sp, ancestors)
			if err != nil || !ok {
				return true, err
			}
			if st, err = lockAsset(ctx, sp, id); err != nil {
				return false, err
			}
			// Holding the asset and its parent pins the whole chain: the
			// asset cannot move and neither can any locked ancestor.
			var parent *string
			if len(ancestors) > 0 {
				parent = &ancestors[len(ancestors)-1]
			}
			if !equalPtr(st.Fields.ParentID, parent) {
				return true, nil
			}
			again, err := ancestorChain(ctx, sp, id)
			return !slices.Equal(chain, again), err
		})
		if err != nil {
			return assetState{}, err
		}
		if !retry {
			return st, nil
		}
	}
	return assetState{}, errHierarchyChanged()
}

// placementOf locks the future parent of an asset (and its ancestors) and
// returns its kind and the location of its root server.
func placementOf(ctx context.Context, tx pgx.Tx, parentID string) (placement, error) {
	chain, err := lockChain(ctx, tx, parentID)
	if err != nil {
		return placement{}, err
	}
	if len(chain) == 0 {
		return placement{}, errParentMissing()
	}
	var p placement
	if err := tx.QueryRow(ctx, `SELECT location_id FROM assets WHERE id = $1`, chain[0]).Scan(&p.RootLocation); err != nil {
		return placement{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT kind FROM assets WHERE id = $1`, parentID).Scan(&p.ParentKind); err != nil {
		return placement{}, err
	}
	return p, nil
}
