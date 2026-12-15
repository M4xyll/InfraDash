package ipam

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/infradash/infradash/internal/server/db"
)

// topSubnetUsage is a subnet that no other subnet contains, with its raw
// usage facts. Top-level subnets are disjoint (two CIDRs either nest or do
// not overlap), so summing them never counts an address twice.
type topSubnetUsage struct {
	Prefix  netip.Prefix
	Gateway *netip.Addr
	Counts  usageCounts
}

func listTopLevelUsage(ctx context.Context, q db.Querier) ([]topSubnetUsage, error) {
	rows, err := q.Query(ctx, `
		SELECT s.cidr::text, host(s.gateway),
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
		if err := rows.Scan(&cidr, &gw, &c.Assigned, &c.Reserved, &c.DHCP, &c.Deprecated,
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
	return out, rows.Err()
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
