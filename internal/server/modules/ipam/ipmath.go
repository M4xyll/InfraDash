package ipam

import (
	"errors"
	"math/big"
	"net/netip"
	"strings"
)

// IP arithmetic shared by validation, usage, slots, free listing and
// allocation. Sizes use math/big because an IPv6 /32 holds 2^96 addresses;
// iteration only ever walks addresses one by one from a starting point, so
// huge ranges are never materialised.

// Smallest accepted prefix lengths (largest subnets).
const (
	minBitsV4 = 8
	minBitsV6 = 32
)

var (
	errInvalidCIDR = errors.New("invalid CIDR")
	errInvalidAddr = errors.New("invalid IP address")
)

// parsePrefix parses a CIDR and normalises it: zones are rejected,
// IPv4-mapped IPv6 prefixes covering only the mapped space are unmapped and
// host bits are cleared ("10.0.0.7/24" → "10.0.0.0/24").
func parsePrefix(s string) (netip.Prefix, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "/") {
		return netip.Prefix{}, errInvalidCIDR
	}
	p, err := netip.ParsePrefix(s)
	if err != nil || p.Addr().Zone() != "" {
		return netip.Prefix{}, errInvalidCIDR
	}
	if p.Addr().Is4In6() && p.Bits() >= 96 {
		p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
	}
	return p.Masked(), nil
}

// parseAddr parses a single host address (no prefix length, no zone).
// IPv4-mapped IPv6 addresses are unmapped so "::ffff:10.0.0.1" and
// "10.0.0.1" are the same address.
func parseAddr(s string) (netip.Addr, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || a.Zone() != "" {
		return netip.Addr{}, errInvalidAddr
	}
	return a.Unmap(), nil
}

// formatAddrText re-formats an address printed by PostgreSQL in Go's
// canonical form; a "/32" or "/128" suffix is tolerated. Unparsable input is
// returned unchanged (it never happens for inet columns).
func formatAddrText(s string) string {
	if a, err := netip.ParseAddr(s); err == nil {
		return a.String()
	}
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Addr().String()
	}
	return s
}

// ipVersion returns 4 or 6.
func ipVersion(a netip.Addr) int {
	if a.Is4() {
		return 4
	}
	return 6
}

// minBits returns the smallest accepted prefix length for the family of p.
func minBits(p netip.Prefix) int {
	if p.Addr().Is4() {
		return minBitsV4
	}
	return minBitsV6
}

// hostBits is the number of host bits of p (32 - bits for IPv4).
func hostBits(p netip.Prefix) int { return p.Addr().BitLen() - p.Bits() }

// prefixSize is the number of addresses of p (2^hostBits).
func prefixSize(p netip.Prefix) *big.Int {
	return new(big.Int).Lsh(big.NewInt(1), uint(hostBits(p)))
}

// lastAddr is the highest address of p (the broadcast address for IPv4).
func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().AsSlice()
	h := hostBits(p)
	for i := len(b) - 1; i >= 0 && h > 0; i-- {
		n := min(h, 8)
		b[i] |= byte(1<<n - 1)
		h -= n
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

// hostRange is the inclusive range of usable host addresses of a subnet.
type hostRange struct {
	First netip.Addr
	Last  netip.Addr
	Count *big.Int
}

// usableRange returns the usable host addresses of p:
//   - IPv4 up to /30: network and broadcast excluded;
//   - IPv4 /31 (RFC 3021): both addresses; /32: the single address;
//   - IPv6 up to /126: the subnet-router anycast address (all host bits zero)
//     excluded; /127 (RFC 6164 point-to-point): both; /128: the single address.
func usableRange(p netip.Prefix) hostRange {
	p = p.Masked()
	first, last := p.Addr(), lastAddr(p)
	count := prefixSize(p)
	h := hostBits(p)
	switch {
	case h <= 1:
		// /31, /32, /127, /128: every address is a host.
	case p.Addr().Is4():
		first, last = first.Next(), last.Prev()
		count.Sub(count, big.NewInt(2))
	default:
		first = first.Next()
		count.Sub(count, big.NewInt(1))
	}
	return hostRange{First: first, Last: last, Count: count}
}

// contains reports whether a is a usable host address of the range.
func (r hostRange) contains(a netip.Addr) bool {
	return a.BitLen() == r.First.BitLen() && r.First.Compare(a) <= 0 && a.Compare(r.Last) <= 0
}

// excludesNetwork reports whether the first address of p is not usable.
func excludesNetwork(p netip.Prefix) bool { return usableRange(p).First != p.Masked().Addr() }

// excludesBroadcast reports whether the last address of p is not usable.
func excludesBroadcast(p netip.Prefix) bool { return usableRange(p).Last != lastAddr(p) }

// addrToInt converts an address to its unsigned integer value.
func addrToInt(a netip.Addr) *big.Int { return new(big.Int).SetBytes(a.AsSlice()) }

// intToAddr converts n back to an address of the given family; ok is false
// when n is negative or does not fit.
func intToAddr(n *big.Int, v6 bool) (netip.Addr, bool) {
	size := 4
	if v6 {
		size = 16
	}
	if n.Sign() < 0 || n.BitLen() > size*8 {
		return netip.Addr{}, false
	}
	a, ok := netip.AddrFromSlice(n.FillBytes(make([]byte, size)))
	return a, ok
}

// nthAddr returns the n-th address (0-based) of p; ok is false when n is out
// of the prefix.
func nthAddr(p netip.Prefix, n *big.Int) (netip.Addr, bool) {
	if n.Sign() < 0 || n.Cmp(prefixSize(p)) >= 0 {
		return netip.Addr{}, false
	}
	v := addrToInt(p.Masked().Addr())
	return intToAddr(v.Add(v, n), !p.Addr().Is4())
}

// addrOffset returns a - base (a may be lower than base: negative result).
func addrOffset(base, a netip.Addr) *big.Int {
	return new(big.Int).Sub(addrToInt(a), addrToInt(base))
}

// addrSource yields recorded addresses in strictly ascending order; ok is
// false once exhausted. Addresses outside the walked range are tolerated.
type addrSource func() (a netip.Addr, ok bool, err error)

// sliceSource adapts a sorted slice to an addrSource (tests and small sets).
func sliceSource(addrs []netip.Addr) addrSource {
	i := 0
	return func() (netip.Addr, bool, error) {
		if i >= len(addrs) {
			return netip.Addr{}, false, nil
		}
		i++
		return addrs[i-1], true, nil
	}
}

// firstFree returns up to limit addresses of r, in ascending order, that are
// neither yielded by taken nor in skip. The walk advances one address at a
// time alongside the sorted taken stream, so its cost is bounded by
// limit + the number of taken addresses passed, whatever the range size.
func firstFree(r hostRange, limit int, taken addrSource, skip reservedAddrs) ([]netip.Addr, error) {
	out := make([]netip.Addr, 0, min(limit, 256))
	if limit <= 0 || r.Count.Sign() <= 0 {
		return out, nil
	}
	next, ok, err := taken()
	if err != nil {
		return nil, err
	}
	for cur := r.First; ; cur = cur.Next() {
		for ok && next.Less(cur) {
			if next, ok, err = taken(); err != nil {
				return nil, err
			}
		}
		if !(ok && next == cur) && !skip.has(cur) {
			out = append(out, cur)
			if len(out) == limit {
				return out, nil
			}
		}
		if cur == r.Last {
			return out, nil
		}
	}
}
