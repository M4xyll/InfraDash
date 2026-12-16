package ipam

import (
	"context"

	"github.com/M4xyll/InfraDash/internal/server/db"
)

// listRanges returns the owned ranges of one subnet, sorted by first address.
func listRanges(ctx context.Context, q db.Querier, subnetID string) ([]SubnetRange, error) {
	rows, err := q.Query(ctx, `
		SELECT id, host(first), host(last), description, created_at
		  FROM ip_subnet_ranges WHERE subnet_id = $1
		 ORDER BY first`, subnetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SubnetRange{}
	for rows.Next() {
		var (
			r     SubnetRange
			first string
			last  string
		)
		if err := rows.Scan(&r.ID, &first, &last, &r.Description, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.First, r.Last = formatAddrText(first), formatAddrText(last)
		r.CreatedAt = r.CreatedAt.UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// rangeIDsFor returns the subnet ids of subs that own at least one range.
// Only the listed ids are queried (batched for list pages).
func rangesOfSubnets(ctx context.Context, q db.Querier, subs []Subnet) error {
	ids := make([]string, 0, len(subs))
	for i := range subs {
		ids = append(ids, subs[i].ID)
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, `
		SELECT subnet_id, id, host(first), host(last), description, created_at
		  FROM ip_subnet_ranges
		 WHERE subnet_id = ANY($1)
		 ORDER BY subnet_id, first`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	bySubnet := make(map[string][]SubnetRange, len(subs))
	for rows.Next() {
		var (
			subnetID string
			r        SubnetRange
			first    string
			last     string
		)
		if err := rows.Scan(&subnetID, &r.ID, &first, &last, &r.Description, &r.CreatedAt); err != nil {
			return err
		}
		r.First, r.Last = formatAddrText(first), formatAddrText(last)
		r.CreatedAt = r.CreatedAt.UTC()
		bySubnet[subnetID] = append(bySubnet[subnetID], r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range subs {
		subs[i].Ranges = bySubnet[subs[i].ID]
		if subs[i].Ranges == nil {
			subs[i].Ranges = []SubnetRange{}
		}
	}
	return nil
}

// insertRange records one owned range; false when it overlaps an existing
// range of the same subnet.
func insertRange(ctx context.Context, q db.Querier, subnetID string, r addrRange, description string) (string, bool, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO ip_subnet_ranges (subnet_id, first, last, description)
		SELECT $1, $2::text::inet, $3::text::inet, $4
		 WHERE NOT EXISTS (
		       SELECT 1 FROM ip_subnet_ranges o
		        WHERE o.subnet_id = $1
		          AND $2::text::inet <= o.last
		          AND $3::text::inet >= o.first)
		RETURNING id`,
		subnetID, r.First.String(), r.Last.String(), description).Scan(&id)
	if db.IsNoRows(err) {
		return "", false, nil
	}
	return id, err == nil, err
}

// deleteRange removes one owned range; false when it does not exist.
func deleteRange(ctx context.Context, q db.Querier, subnetID, id string) (bool, error) {
	tag, err := q.Exec(ctx, `DELETE FROM ip_subnet_ranges WHERE id = $1 AND subnet_id = $2`, id, subnetID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// countRanges returns the number of owned ranges of a subnet.
func countRanges(ctx context.Context, q db.Querier, subnetID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*)::int FROM ip_subnet_ranges WHERE subnet_id = $1`, subnetID).Scan(&n)
	return n, err
}

// recordedInRange counts the recorded rows of one subnet by status, limited
// to its owned ranges (rows outside the ranges do not consume them).
func recordedInRange(ctx context.Context, q db.Querier, subnetID string) (usageCounts, error) {
	var c usageCounts
	err := q.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE a.status = 'assigned')::int,
		       count(*) FILTER (WHERE a.status = 'reserved')::int,
		       count(*) FILTER (WHERE a.status = 'dhcp')::int,
		       count(*) FILTER (WHERE a.status = 'deprecated')::int
		  FROM ip_addresses a
		 WHERE a.subnet_id = $1
		   AND EXISTS (SELECT 1 FROM ip_subnet_ranges r
		                WHERE r.subnet_id = $1 AND a.address BETWEEN r.first AND r.last)`,
		subnetID).
		Scan(&c.Assigned, &c.Reserved, &c.DHCP, &c.Deprecated)
	return c, err
}

// recordedInRangeSubnets is recordedInRange for a whole page of subnets in
// one query (the ranges of different subnets never overlap).
func recordedInRangeSubnets(ctx context.Context, q db.Querier, ids []string) (map[string]usageCounts, error) {
	rows, err := q.Query(ctx, `
		SELECT a.subnet_id,
		       count(*) FILTER (WHERE a.status = 'assigned')::int,
		       count(*) FILTER (WHERE a.status = 'reserved')::int,
		       count(*) FILTER (WHERE a.status = 'dhcp')::int,
		       count(*) FILTER (WHERE a.status = 'deprecated')::int
		  FROM ip_addresses a
		 WHERE a.subnet_id = ANY($1)
		   AND EXISTS (SELECT 1 FROM ip_subnet_ranges r
		                WHERE r.subnet_id = a.subnet_id AND a.address BETWEEN r.first AND r.last)
		 GROUP BY a.subnet_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]usageCounts, len(ids))
	for rows.Next() {
		var (
			id string
			c  usageCounts
		)
		if err := rows.Scan(&id, &c.Assigned, &c.Reserved, &c.DHCP, &c.Deprecated); err != nil {
			return nil, err
		}
		out[id] = c
	}
	return out, rows.Err()
}
