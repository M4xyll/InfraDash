package inventory

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// treeRow is the slim projection of an asset used to build the tree.
type treeRow struct {
	ID         string
	Kind       string
	Subtype    string
	Name       string
	Status     string
	ParentID   *string
	LocationID *string
}

// loadTree reads the locations and assets of the tree in one read-only
// snapshot so both lists agree. locationFilter is "", filterNone or a UUID.
func loadTree(ctx context.Context, pool *pgxpool.Pool, locationFilter string) ([]Location, []treeRow, error) {
	var locs []Location
	var rows []treeRow
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			var err error
			switch locationFilter {
			case "":
				locs, err = allLocations(ctx, tx)
			case filterNone:
				locs = []Location{}
			default:
				var l Location
				if l, err = getLocation(ctx, tx, locationFilter); err == nil {
					locs = []Location{l}
				} else if isNotFound(err) {
					locs, err = []Location{}, nil
				}
			}
			if err != nil {
				return err
			}
			rows, err = treeAssetRows(ctx, tx, locationFilter)
			return err
		})
	return locs, rows, err
}

// treeAssetRows returns the assets of the tree ordered by name. Children
// carry their root's location, so one filter selects whole subtrees.
func treeAssetRows(ctx context.Context, q db.Querier, locationFilter string) ([]treeRow, error) {
	sql := `SELECT id, kind, subtype, name, status, parent_id, location_id FROM assets`
	var args []any
	switch locationFilter {
	case "":
	case filterNone:
		sql += ` WHERE location_id IS NULL`
	default:
		sql += ` WHERE location_id = $1`
		args = append(args, locationFilter)
	}
	rows, err := q.Query(ctx, sql+` ORDER BY lower(name), id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []treeRow{}
	for rows.Next() {
		var r treeRow
		if err := rows.Scan(&r.ID, &r.Kind, &r.Subtype, &r.Name, &r.Status, &r.ParentID, &r.LocationID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// tagCounts serves GET /assets/tags: every tag in use with its asset count,
// most used first.
func tagCounts(ctx context.Context, q db.Querier) ([]TagCount, error) {
	rows, err := q.Query(ctx, `
		SELECT t.tag, count(*)
		  FROM assets a, unnest(a.tags) AS t(tag)
		 GROUP BY t.tag
		 ORDER BY count(*) DESC, t.tag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var t TagCount
		if err := rows.Scan(&t.Tag, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// isNotFound reports a 404 client error.
func isNotFound(err error) bool {
	e, ok := httpx.AsError(err)
	return ok && e.Status == http.StatusNotFound
}
