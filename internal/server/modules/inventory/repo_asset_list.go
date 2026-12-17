package inventory

import (
	"context"
	"fmt"
	"strings"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// filterNone is the special value of parent_id / location_id meaning "IS NULL".
const filterNone = "none"

// assetFilter holds the GET /assets query (validated by parseAssetFilter).
type assetFilter struct {
	Kind       string
	Subtype    string
	ParentID   string // uuid, filterNone (roots) or ""
	LocationID string // uuid, filterNone (unassigned) or ""
	Status     string
	Tag        string
	Source     string
	Q          string
	Sort       string
	Page       httpx.Page
}

// Status and kind sorts follow severity and hierarchy rather than the
// alphabet: problems first, servers before their guests.
const (
	statusRank = `CASE a.status WHEN 'down' THEN 0 WHEN 'degraded' THEN 1 WHEN 'unknown' THEN 2
	              WHEN 'maintenance' THEN 3 WHEN 'monitoring_off' THEN 3 ELSE 4 END`
	kindRank = `CASE a.kind WHEN 'server' THEN 0 WHEN 'vm' THEN 1 ELSE 2 END`
)

// assetSorts is the ORDER BY allow-list (docs/api.md §3).
var assetSorts = map[string]string{
	"name":        "lower(a.name)",
	"-name":       "lower(a.name) DESC",
	"status":      statusRank + ", lower(a.name)",
	"-status":     statusRank + " DESC, lower(a.name)",
	"created_at":  "a.created_at",
	"-created_at": "a.created_at DESC",
	"kind":        kindRank + ", lower(a.name)",
}

// assetSortKeys lists the accepted sort values (error messages).
var assetSortKeys = []string{"name", "-name", "status", "-status", "created_at", "-created_at", "kind"}

// buildAssetWhere returns the WHERE clause, its positional arguments and
// whether it references the primary IP lateral join.
func buildAssetWhere(f assetFilter) (string, []any, bool) {
	var conds []string
	var args []any
	usesPIP := false
	arg := func(v any) int {
		args = append(args, v)
		return len(args)
	}
	if f.Kind != "" {
		conds = append(conds, fmt.Sprintf("a.kind = $%d", arg(f.Kind)))
	}
	if f.Subtype != "" {
		conds = append(conds, fmt.Sprintf("a.subtype = $%d", arg(f.Subtype)))
	}
	switch f.ParentID {
	case "":
	case filterNone:
		conds = append(conds, "a.parent_id IS NULL")
	default:
		conds = append(conds, fmt.Sprintf("a.parent_id = $%d", arg(f.ParentID)))
	}
	switch f.LocationID {
	case "":
	case filterNone:
		conds = append(conds, "a.location_id IS NULL")
	default:
		conds = append(conds, fmt.Sprintf("a.location_id = $%d", arg(f.LocationID)))
	}
	if f.Status != "" {
		conds = append(conds, fmt.Sprintf("a.status = $%d", arg(f.Status)))
	}
	if f.Tag != "" {
		conds = append(conds, fmt.Sprintf("$%d = ANY (a.tags)", arg(f.Tag)))
	}
	if f.Source != "" {
		conds = append(conds, fmt.Sprintf("a.source = $%d", arg(f.Source)))
	}
	if f.Q != "" {
		usesPIP = true
		like, prefix, tag := arg(likePattern(f.Q)), arg(prefixPattern(f.Q)), arg(strings.ToLower(f.Q))
		conds = append(conds, fmt.Sprintf(
			"(a.name ILIKE $%[1]d OR a.hostname ILIKE $%[1]d OR pip.address LIKE $%[2]d OR $%[3]d = ANY (a.tags))",
			like, prefix, tag))
	}
	if len(conds) == 0 {
		return "", args, usesPIP
	}
	return " WHERE " + strings.Join(conds, " AND "), args, usesPIP
}

// listAssets serves GET /assets.
func listAssets(ctx context.Context, q db.Querier, f assetFilter) ([]Asset, int, error) {
	where, args, usesPIP := buildAssetWhere(f)
	countSQL := `SELECT count(*) FROM assets a`
	if usesPIP {
		countSQL += " " + primaryIPJoin
	}
	var total int
	if err := q.QueryRow(ctx, countSQL+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count assets: %w", err)
	}
	order, ok := assetSorts[f.Sort]
	if !ok {
		order = assetSorts["name"]
	}
	args = append(args, f.Page.Limit, f.Page.Offset)
	suffix := fmt.Sprintf(`%s ORDER BY %s, a.id LIMIT $%d OFFSET $%d`, where, order, len(args)-1, len(args))
	items, err := queryAssets(ctx, q, suffix, args...)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
