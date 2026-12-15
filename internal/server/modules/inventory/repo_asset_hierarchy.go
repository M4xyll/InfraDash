package inventory

import (
	"context"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// maxDepthSQL bounds every recursive walk. The kind rules allow three levels
// (server > vm > container); the bound only protects against rows written
// outside this module.
const maxDepthSQL = "16"

// ancestorsCTE walks up from $1 (included, depth 0).
const ancestorsCTE = `WITH RECURSIVE up AS (
        SELECT id, parent_id, 0 AS depth FROM assets WHERE id = $1
        UNION ALL
        SELECT p.id, p.parent_id, up.depth + 1
          FROM up JOIN assets p ON p.id = up.parent_id
         WHERE up.depth < ` + maxDepthSQL + `)`

// descendantsCTE walks down from $1 (excluded).
const descendantsCTE = `WITH RECURSIVE down AS (
        SELECT id, 1 AS depth FROM assets WHERE parent_id = $1
        UNION ALL
        SELECT c.id, down.depth + 1
          FROM down JOIN assets c ON c.parent_id = down.id
         WHERE down.depth < ` + maxDepthSQL + `)`

// placement is what a child inherits from its future parent.
type placement struct {
	ParentKind   string
	RootLocation *string
}

func errParentMissing() *httpx.Error { return httpx.FieldError("parent_id", "does not exist") }

// isSelfOrAncestor reports whether assetID is candidate or one of its
// ancestors, i.e. whether attaching assetID under candidate creates a cycle.
func isSelfOrAncestor(ctx context.Context, q db.Querier, assetID, candidate string) (bool, error) {
	var found bool
	err := q.QueryRow(ctx, ancestorsCTE+` SELECT EXISTS (SELECT 1 FROM up WHERE id = $2)`, candidate, assetID).Scan(&found)
	return found, err
}

// subtreeKeys lists the descendants of id (deepest last, id excluded).
func subtreeKeys(ctx context.Context, q db.Querier, id string) ([]assetKey, error) {
	return queryAssetKeys(ctx, q, descendantsCTE+`
		SELECT a.id, a.kind FROM down JOIN assets a ON a.id = down.id ORDER BY down.depth, a.id`, id)
}

// setSubtreeLocation copies loc to every descendant of id whose location
// differs, returning the updated rows.
func setSubtreeLocation(ctx context.Context, q db.Querier, id string, loc *string) ([]assetKey, error) {
	return queryAssetKeys(ctx, q, descendantsCTE+`
		UPDATE assets a SET location_id = $2, updated_at = now()
		  FROM down
		 WHERE a.id = down.id AND a.location_id IS DISTINCT FROM $2::uuid
		RETURNING a.id, a.kind`, id, loc)
}

// ancestorRefs returns the ancestors of id, root first (id excluded).
func ancestorRefs(ctx context.Context, q db.Querier, id string) ([]apitypes.AssetRef, error) {
	rows, err := q.Query(ctx, ancestorsCTE+`
		SELECT a.id, a.kind, a.name, a.status
		  FROM up JOIN assets a ON a.id = up.id
		 WHERE up.depth > 0
		 ORDER BY up.depth DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []apitypes.AssetRef{}
	for rows.Next() {
		var r apitypes.AssetRef
		if err := rows.Scan(&r.ID, &r.Kind, &r.Name, &r.Status); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
