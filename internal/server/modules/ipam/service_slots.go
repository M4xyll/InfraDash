package ipam

import (
	"context"
	"math/big"
	"net/http"
	"net/netip"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// Slot grid and free listing limits (docs/api.md §4).
const (
	defaultSlotLimit = 256
	maxSlotLimit     = 1024
	defaultFreeLimit = 10
	maxFreeLimit     = 256
)

// subnetBasics loads what address walks need: the prefix and the gateway.
func subnetBasics(ctx context.Context, q db.Querier, id string) (netip.Prefix, *netip.Addr, error) {
	var (
		cidr string
		gw   *string
	)
	err := q.QueryRow(ctx, `SELECT cidr::text, host(gateway) FROM ip_subnets WHERE id = $1`, id).Scan(&cidr, &gw)
	if db.IsNoRows(err) {
		return netip.Prefix{}, nil, errSubnetNotFound()
	}
	if err != nil {
		return netip.Prefix{}, nil, err
	}
	p, err := parsePrefix(cidr)
	if err != nil {
		return netip.Prefix{}, nil, err
	}
	return p, gatewayAddr(gw), nil
}

// slots returns the page [offset, offset+limit) of every address of an IPv4
// subnet with its status. total is the subnet size (≤ 2^24 for a /8).
func (m *Module) slots(ctx context.Context, id string, page httpx.Page) (httpx.List[SubnetSlot], error) {
	p, gw, err := subnetBasics(ctx, m.pool, id)
	if err != nil {
		return httpx.List[SubnetSlot]{}, err
	}
	if !p.Addr().Is4() {
		return httpx.List[SubnetSlot]{}, httpx.NewError(http.StatusUnprocessableEntity, httpx.CodeValidation,
			"The address grid is only available for IPv4 subnets")
	}
	size := int(prefixSize(p).Int64())
	if page.Offset >= size {
		return httpx.NewList([]SubnetSlot{}, size, page), nil
	}
	n := min(page.Limit, size-page.Offset)
	first, _ := nthAddr(p, big.NewInt(int64(page.Offset)))
	last, _ := nthAddr(p, big.NewInt(int64(page.Offset+n-1)))
	recorded, err := addressesBetween(ctx, m.pool, first, last)
	if err != nil {
		return httpx.List[SubnetSlot]{}, err
	}
	reserved, err := subnetReserved(ctx, m.pool, p, gw)
	if err != nil {
		return httpx.List[SubnetSlot]{}, err
	}
	owned, err := m.ownedRanges(ctx, m.pool, id)
	if err != nil {
		return httpx.List[SubnetSlot]{}, err
	}
	return httpx.NewList(buildSlots(first, n, recorded, reserved, owned), size, page), nil
}

// buildSlots renders n consecutive addresses from first. A recorded row
// always wins (it carries the data); otherwise the reserved positions of the
// subnet and of its nested subnets are flagged, the addresses outside the
// owned ranges (when the subnet owns some) are "not ours" and everything
// else is free.
func buildSlots(first netip.Addr, n int, recorded []IPAddress, reserved reservedAddrs, owned []addrRange) []SubnetSlot {
	byAddr := make(map[netip.Addr]*IPAddress, len(recorded))
	for i := range recorded {
		if a, err := parseAddr(recorded[i].Address); err == nil {
			byAddr[a] = &recorded[i]
		}
	}
	out := make([]SubnetSlot, 0, n)
	a := first
	for range n {
		slot := SubnetSlot{Address: a.String(), Status: slotFree}
		if ip := byAddr[a]; ip != nil {
			slot.Status, slot.IP = ip.Status, ip
		} else if why, ok := reserved[a]; ok {
			slot.Status = why
		} else if !inRanges(owned, a) {
			slot.Status = slotNotOurs
		}
		out = append(out, slot)
		a = a.Next()
	}
	return out
}

// freeAddresses returns the first limit free usable addresses of a subnet,
// skipping reserved positions (nested subnets' included) like allocations,
// and restricted to the owned ranges when the subnet owns some.
func (m *Module) freeAddresses(ctx context.Context, id string, limit int) ([]string, error) {
	p, gw, err := subnetBasics(ctx, m.pool, id)
	if err != nil {
		return nil, err
	}
	reserved, err := subnetReserved(ctx, m.pool, p, gw)
	if err != nil {
		return nil, err
	}
	owned, err := m.ownedRanges(ctx, m.pool, id)
	if err != nil {
		return nil, err
	}
	candidates := allocateCandidates(owned, usableRange(p))
	first, last := rangeBounds(owned, usableRange(p))
	free, err := firstFreeAcross(candidates, limit, takenAddrs(ctx, m.pool, first, last), reserved)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(free))
	for _, a := range free {
		out = append(out, a.String())
	}
	return out, nil
}

// ownedRanges loads the owned ranges of a subnet in Go form (nil when none).
func (m *Module) ownedRanges(ctx context.Context, q db.Querier, id string) ([]addrRange, error) {
	rs, err := listRanges(ctx, q, id)
	if err != nil {
		return nil, err
	}
	return rangesHost(rs), nil
}

// takenAddrs opens the recorded-address stream between first and last
// (multi-value expansion of rangeBounds/boundsOf is not legal mid-call).
func takenAddrs(ctx context.Context, q db.Querier, first, last netip.Addr) addrSource {
	return recordedAddrs(ctx, q, first, last)
}

// rangeBounds returns the smallest range covering every candidate range, for
// the recorded-address stream of the free walk (the whole usable range when
// the subnet owns none).
func rangeBounds(owned []addrRange, usable hostRange) (netip.Addr, netip.Addr) {
	if len(owned) == 0 {
		return usable.First, usable.Last
	}
	first, last := owned[0].First, owned[0].Last
	for _, r := range owned[1:] {
		if r.First.Compare(first) < 0 {
			first = r.First
		}
		if r.Last.Compare(last) > 0 {
			last = r.Last
		}
	}
	return first, last
}

// firstFreeAcross walks the candidate ranges in order and returns up to limit
// free addresses, skipping the reserved positions and the recorded rows. The
// taken stream must be sorted across all the ranges (the walk advances it
// only forwards, so rows outside the ranges are skipped for free).
func firstFreeAcross(candidates []hostRange, limit int, taken addrSource, skip reservedAddrs) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, r := range candidates {
		free, err := firstFree(r, limit-len(out), taken, skip)
		if err != nil {
			return nil, err
		}
		out = append(out, free...)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}
