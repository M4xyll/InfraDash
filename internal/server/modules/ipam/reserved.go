package ipam

import (
	"context"
	"net/netip"

	"github.com/infradash/infradash/internal/server/db"
)

// reservedAddrs maps the addresses of a subnet that are never handed out to
// the slot status explaining why (network, broadcast or gateway).
type reservedAddrs map[netip.Addr]string

// has reports whether a is reserved (a nil set reserves nothing).
func (r reservedAddrs) has(a netip.Addr) bool {
	_, ok := r[a]
	return ok
}

// subnetReserve is what defines the reserved addresses of one subnet.
type subnetReserve struct {
	Prefix  netip.Prefix
	Gateway *netip.Addr
}

// addReserved records the reserved positions of one subnet: its network and
// broadcast addresses when they are excluded from its usable range (IPv4
// below /31; the IPv6 subnet-router anycast address) and its gateway. An
// address already recorded keeps its first status.
func (r reservedAddrs) addReserved(s subnetReserve) {
	p := s.Prefix.Masked()
	put := func(a netip.Addr, status string) {
		if _, ok := r[a]; !ok {
			r[a] = status
		}
	}
	if excludesNetwork(p) {
		put(p.Addr(), slotNetwork)
	}
	if excludesBroadcast(p) {
		put(lastAddr(p), slotBroadcast)
	}
	if s.Gateway != nil && p.Contains(*s.Gateway) {
		put(*s.Gateway, slotGateway)
	}
}

// reservedPositions returns the reserved addresses of the subnet p (gateway
// gw) and of every subnet nested in it. Walking a parent subnet must skip the
// nested subnets' network, broadcast and gateway too: allocating from the
// parent would otherwise hand out a child's router or broadcast address, and
// the new row would then be linked to that child.
func reservedPositions(p netip.Prefix, gw *netip.Addr, nested []subnetReserve) reservedAddrs {
	out := reservedAddrs{}
	out.addReserved(subnetReserve{Prefix: p, Gateway: gw})
	for _, s := range nested {
		if s.Prefix.Addr().BitLen() == p.Addr().BitLen() && s.Prefix.Bits() > p.Bits() && p.Contains(s.Prefix.Addr()) {
			out.addReserved(s)
		}
	}
	return out
}

// nestedSubnets returns the subnets strictly contained in p with their
// gateway, least specific first. Callers that allocate hold the IPAM link lock
// (shared), so no subnet can be created or deleted while they walk.
func nestedSubnets(ctx context.Context, q db.Querier, p netip.Prefix) ([]subnetReserve, error) {
	rows, err := q.Query(ctx, `
		SELECT cidr::text, host(gateway) FROM ip_subnets
		 WHERE cidr << $1::cidr
		 ORDER BY masklen(cidr), cidr`, p.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []subnetReserve
	for rows.Next() {
		var (
			cidr string
			gw   *string
		)
		if err := rows.Scan(&cidr, &gw); err != nil {
			return nil, err
		}
		np, err := parsePrefix(cidr)
		if err != nil {
			return nil, err
		}
		out = append(out, subnetReserve{Prefix: np, Gateway: gatewayAddr(gw)})
	}
	return out, rows.Err()
}

// subnetReserved loads the reserved addresses of p and of its nested subnets.
func subnetReserved(ctx context.Context, q db.Querier, p netip.Prefix, gw *netip.Addr) (reservedAddrs, error) {
	nested, err := nestedSubnets(ctx, q, p)
	if err != nil {
		return nil, err
	}
	return reservedPositions(p, gw, nested), nil
}
