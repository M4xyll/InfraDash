package views

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// resultTypeOrder breaks rank ties between categories.
var resultTypeOrder = map[string]int{
	resultAsset: 0, resultLocation: 1, resultSubnet: 2, resultIP: 3, resultBackupTarget: 4, resultMonitor: 5,
}

// scopeFor derives the searchable categories from the caller's permissions:
// a category the caller cannot read is never queried.
func scopeFor(p *identity.Principal) searchScope {
	return searchScope{
		Assets:        p.Has(identity.PermAssetsRead),
		IPAM:          p.Has(identity.PermIPAMRead),
		BackupTargets: p.Has(identity.PermStorageRead),
		Monitors:      p.Has(identity.PermMonitoringRead),
	}
}

// parseSearchQuery validates q (>= 2 characters once trimmed) and limit
// (1..25, default 10).
func parseSearchQuery(values url.Values, scope searchScope) (searchQuery, error) {
	term := strings.ToLower(strings.TrimSpace(values.Get("q")))
	if utf8.RuneCountInString(term) > 200 {
		term = string([]rune(term)[:200])
	}
	if utf8.RuneCountInString(term) < searchMinQuery {
		return searchQuery{}, httpx.FieldError("q", "must be at least 2 characters")
	}
	if hasControlChars(term) {
		return searchQuery{}, httpx.FieldError("q", "contains invalid characters")
	}
	limit := searchDefaultLimit
	if raw := values.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > searchMaxLimit {
			return searchQuery{}, httpx.FieldError("limit", "must be between 1 and 25")
		}
		limit = n
	}
	escaped := escapeLike(term)
	return searchQuery{Term: term, Prefix: escaped + "%", Contains: "%" + escaped + "%", Limit: limit, Scope: scope}, nil
}

// escapeLike escapes the LIKE metacharacters (backslash is PostgreSQL's
// default LIKE escape character) so user input only matches literally.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// looksLikeIPPrefix reports whether s can be the beginning of a textual IPv4
// or IPv6 address; other queries skip the address scan.
func looksLikeIPPrefix(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r == '.' || r == ':') {
			return false
		}
	}
	return s != ""
}

// mergeHits orders hits across categories (rank, then category, then the
// per-category order) and keeps the first limit.
func mergeHits(hits []searchHit, limit int) []SearchResult {
	type ordered struct {
		hit searchHit
		pos int
	}
	tmp := make([]ordered, len(hits))
	for i, h := range hits {
		tmp[i] = ordered{hit: h, pos: i}
	}
	slices.SortStableFunc(tmp, func(a, b ordered) int {
		return cmp.Or(cmp.Compare(a.hit.Rank, b.hit.Rank),
			cmp.Compare(resultTypeOrder[a.hit.Result.Type], resultTypeOrder[b.hit.Result.Type]),
			cmp.Compare(a.pos, b.pos))
	})
	out := make([]SearchResult, 0, min(len(tmp), limit))
	for _, o := range tmp {
		if len(out) == limit {
			break
		}
		out = append(out, o.hit.Result)
	}
	return out
}

// search runs the query over every readable category.
func (m *Module) search(ctx context.Context, q searchQuery) ([]SearchResult, error) {
	if q.Scope.empty() {
		return []SearchResult{}, nil
	}
	hits, err := loadSearchHits(ctx, m.pool, q)
	if err != nil {
		return nil, err
	}
	return mergeHits(hits, q.Limit), nil
}

// --- SPA links (docs/api.md §10) ---------------------------------------------

func assetURL(id string) string  { return "/assets/" + id }
func subnetURL(id string) string { return "/ipam/subnets/" + id }

// ipURL links an address to its asset page when it is assigned to an asset
// the caller may read, else to its subnet page, else to the IPAM overview.
func ipURL(assetID, subnetID *string, canReadAssets bool) string {
	switch {
	case assetID != nil && canReadAssets:
		return assetURL(*assetID)
	case subnetID != nil:
		return subnetURL(*subnetID)
	default:
		return "/ipam"
	}
}
