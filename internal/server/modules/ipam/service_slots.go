package ipam

import (
	"context"
	"math/big"
	"net/http"
	"net/netip"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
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
	return httpx.NewList(buildSlots(first, n, recorded, reserved), size, page), nil
}

// buildSlots renders n consecutive addresses from first. A recorded row
// always wins (it carries the data); otherwise the reserved positions of the
// subnet and of its nested subnets are flagged and everything else is free.
func buildSlots(first netip.Addr, n int, recorded []IPAddress, reserved reservedAddrs) []SubnetSlot {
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
		}
		out = append(out, slot)
		a = a.Next()
	}
	return out
}

// freeAddresses returns the first limit free usable addresses of a subnet,
// skipping reserved positions (nested subnets' included) like allocations.
func (m *Module) freeAddresses(ctx context.Context, id string, limit int) ([]string, error) {
	p, gw, err := subnetBasics(ctx, m.pool, id)
	if err != nil {
		return nil, err
	}
	reserved, err := subnetReserved(ctx, m.pool, p, gw)
	if err != nil {
		return nil, err
	}
	r := usableRange(p)
	free, err := firstFree(r, limit, recordedAddrs(ctx, m.pool, r.First, r.Last), reserved)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(free))
	for _, a := range free {
		out = append(out, a.String())
	}
	return out, nil
}
