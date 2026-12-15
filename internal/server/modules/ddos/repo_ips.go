package ddos

import (
	"context"
	"net/netip"
	"strconv"
	"strings"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// ipFilter holds the GET /ddos/ips query parameters.
type ipFilter struct {
	IntegrationID string
	UnderAttack   *bool
}

func (f ipFilter) where() (string, []any) {
	var (
		conds []string
		args  []any
	)
	if f.IntegrationID != "" {
		args = append(args, f.IntegrationID)
		conds = append(conds, "p.integration_id = $"+strconv.Itoa(len(args))+"::uuid")
	}
	if f.UnderAttack != nil {
		args = append(args, *f.UnderAttack)
		conds = append(conds, "p.under_attack = $"+strconv.Itoa(len(args)))
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// listProtectedIPs returns a page of protected IPs (attacked first, then by
// address) and the total count.
func listProtectedIPs(ctx context.Context, q db.Querier, f ipFilter, p httpx.Page) ([]ProtectedIP, int, error) {
	where, args := f.where()
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM ddos_protected_ips p`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	n := len(args)
	args = append(args, p.Limit, p.Offset)
	rows, err := q.Query(ctx, `
		SELECT i.id::text, i.name, p.ip, a.id::text, a.kind, a.name, a.status,
		       p.mitigation, p.under_attack, p.updated_at
		FROM ddos_protected_ips p
		JOIN integrations i ON i.id = p.integration_id
		LEFT JOIN assets a ON a.id = p.asset_id`+where+`
		ORDER BY p.under_attack DESC, p.ip, lower(i.name), i.id
		LIMIT $`+strconv.Itoa(n+1)+` OFFSET $`+strconv.Itoa(n+2), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]ProtectedIP, 0, p.Limit)
	for rows.Next() {
		var (
			it                                   ProtectedIP
			prefix                               netip.Prefix
			assetID, assetKind, assetName, aStat *string
		)
		if err := rows.Scan(&it.Integration.ID, &it.Integration.Name, &prefix,
			&assetID, &assetKind, &assetName, &aStat,
			&it.Mitigation, &it.UnderAttack, &it.UpdatedAt); err != nil {
			return nil, 0, err
		}
		it.IP = formatPrefix(prefix)
		it.Asset = assetRef(assetID, assetKind, assetName, aStat)
		it.UpdatedAt = it.UpdatedAt.UTC()
		items = append(items, it)
	}
	return items, total, rows.Err()
}
