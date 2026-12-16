package ipam

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/M4xyll/InfraDash/internal/server/db"
)

// topSubnetUsage is a subnet that no other subnet contains, with its raw
// usage facts. Top-level subnets are disjoint (two CIDRs either nest or do
// not overlap), so summing them never counts an address twice.
type topSubnetUsage struct {
	ID       string
	Prefix   netip.Prefix
	Gateway  *netip.Addr
	Counts   usageCounts
	Ranges   []addrRange // owned ranges (empty when the subnet owns none)
	InRanges usageCounts // recorded rows inside the owned ranges
}

func listTopLevelUsage(ctx context.Context, q db.Querier) ([]topSubnetUsage, error) {
	rows, err := q.Query(ctx, `
		SELECT s.id, s.cidr::text, host(s.gateway),
		       u.assigned, u.reserved, u.dhcp, u.deprecated, u.net_rec, u.bcast_rec, u.gw_rec
		  FROM ip_subnets s`+usageLateral+`
		 WHERE NOT EXISTS (SELECT 1 FROM ip_subnets p WHERE p.cidr >> s.cidr)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []topSubnetUsage{}
	for rows.Next() {
		var (
			cidr string
			gw   *string
			x    topSubnetUsage
			c    = &x.Counts
		)
		if err := rows.Scan(&x.ID, &cidr, &gw, &c.Assigned, &c.Reserved, &c.DHCP, &c.Deprecated,
			&c.NetworkRecorded, &c.BroadcastRecorded, &c.GatewayRecorded); err != nil {
			return nil, err
		}
		if x.Prefix, err = parsePrefix(cidr); err != nil {
			return nil, fmt.Errorf("ipam: stored cidr %q: %w", cidr, err)
		}
		if gw != nil {
			if a, err := parseAddr(*gw); err == nil {
				x.Gateway = &a
			}
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := attachTopRanges(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

// attachTopRanges loads, in one query each, the owned ranges of the top-level
// subnets and the recorded rows inside them (only subnets owning ranges are
// affected; the rest keep their raw counts).
func attachTopRanges(ctx context.Context, q db.Querier, tops []topSubnetUsage) error {
	ids := make([]string, 0, len(tops))
	for i := range tops {
		ids = append(ids, tops[i].ID)
	}
	if len(ids) == 0 {
		return nil
	}
	ranges, err := q.Query(ctx, `
		SELECT subnet_id, host(first), host(last)
		  FROM ip_subnet_ranges
		 WHERE subnet_id = ANY($1)
		 ORDER BY subnet_id, first`, ids)
	if err != nil {
		return err
	}
	defer ranges.Close()
	bySubnet := map[string][]addrRange{}
	for ranges.Next() {
		var (
			subnetID    string
			first, last string
		)
		if err := ranges.Scan(&subnetID, &first, &last); err != nil {
			return err
		}
		f, err1 := parseAddr(first)
		l, err2 := parseAddr(last)
		if err1 != nil || err2 != nil {
			continue
		}
		bySubnet[subnetID] = append(bySubnet[subnetID], addrRange{First: f, Last: l})
	}
	if err := ranges.Err(); err != nil {
		return err
	}
	if len(bySubnet) == 0 {
		return nil
	}
	inRange, err := recordedInRangeSubnets(ctx, q, ids)
	if err != nil {
		return err
	}
	for i := range tops {
		owned := bySubnet[tops[i].ID]
		if len(owned) == 0 {
			continue
		}
		tops[i].Ranges = owned
		tops[i].InRanges = inRange[tops[i].ID]
	}
	return nil
}

// summaryCounts returns the number of subnets, of recorded addresses and of
// assigned IPv4 addresses inside a public subnet.
func summaryCounts(ctx context.Context, q db.Querier) (subnets, addresses, publicV4 int, err error) {
	err = q.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM ip_subnets)::int,
		       (SELECT count(*) FROM ip_addresses)::int,
		       (SELECT count(*) FROM ip_addresses a
		         WHERE a.status = 'assigned' AND family(a.address) = 4
		           AND EXISTS (SELECT 1 FROM ip_subnets s WHERE s.is_public AND s.cidr >>= a.address))::int`).
		Scan(&subnets, &addresses, &publicV4)
	return subnets, addresses, publicV4, err
}
