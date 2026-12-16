package ipam

import (
	"math/big"
	"net/netip"
	"testing"
)

func TestAddrRangeCount(t *testing.T) {
	cases := []struct {
		name  string
		first string
		last  string
		want  string
	}{
		{"single", "10.0.0.5", "10.0.0.5", "1"},
		{"six", "10.0.0.5", "10.0.0.10", "6"},
		{"whole /24 usable", "10.0.0.1", "10.0.0.254", "254"},
		{"v6", "2001:db8::1", "2001:db8::10", "16"},
	}
	for _, tc := range cases {
		r := addrRange{First: netip.MustParseAddr(tc.first), Last: netip.MustParseAddr(tc.last)}
		want := new(big.Int)
		want.SetString(tc.want, 10)
		if got := r.count(); got.Cmp(want) != 0 {
			t.Errorf("%s: count = %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestAddrRangeContains(t *testing.T) {
	r := addrRange{First: netip.MustParseAddr("10.0.0.10"), Last: netip.MustParseAddr("10.0.0.19")}
	for _, a := range []string{"10.0.0.10", "10.0.0.15", "10.0.0.19"} {
		if !r.contains(netip.MustParseAddr(a)) {
			t.Errorf("%s should be contained", a)
		}
	}
	for _, a := range []string{"10.0.0.9", "10.0.0.20", "10.1.0.10"} {
		if r.contains(netip.MustParseAddr(a)) {
			t.Errorf("%s should not be contained", a)
		}
	}
	if r.contains(netip.MustParseAddr("2001:db8::10")) {
		t.Error("a v6 address is never contained in a v4 range")
	}
}

func TestInRanges(t *testing.T) {
	owned := []addrRange{
		{First: netip.MustParseAddr("10.0.0.10"), Last: netip.MustParseAddr("10.0.0.19")},
		{First: netip.MustParseAddr("10.0.0.100"), Last: netip.MustParseAddr("10.0.0.109")},
	}
	if !inRanges(nil, netip.MustParseAddr("10.0.0.5")) {
		t.Error("no ranges means everything is ours")
	}
	if !inRanges(owned, netip.MustParseAddr("10.0.0.105")) {
		t.Error("10.0.0.105 is inside the second range")
	}
	if inRanges(owned, netip.MustParseAddr("10.0.0.50")) {
		t.Error("10.0.0.50 is between the ranges")
	}
}

func TestWithRanges(t *testing.T) {
	p := netip.MustParsePrefix("10.0.0.0/24")
	owned := []addrRange{{First: netip.MustParseAddr("10.0.0.10"), Last: netip.MustParseAddr("10.0.0.19")}}

	// No gateway, no rows: usable = 10, free = 10, not ours = 254 - 10.
	u := computeUsage(p, nil, usageCounts{}).withRanges(owned, nil, usageCounts{}, false)
	if u.Usable.String() != "10" || u.Free.String() != "10" || u.NotOurs.String() != "244" {
		t.Fatalf("usable/free/not_ours = %s/%s/%s, want 10/10/244", u.Usable, u.Free, u.NotOurs)
	}

	// An unrecorded gateway inside the ranges still consumes one address.
	gw := netip.MustParseAddr("10.0.0.12")
	u = computeUsage(p, &gw, usageCounts{}).withRanges(owned, &gw, usageCounts{}, false)
	if u.Free.String() != "9" {
		t.Fatalf("free with unrecorded in-range gateway = %s, want 9", u.Free)
	}
	// A recorded gateway is counted once, through its row.
	u = computeUsage(p, &gw, usageCounts{}).withRanges(owned, &gw, usageCounts{Assigned: 1}, true)
	if u.Free.String() != "9" {
		t.Fatalf("free with recorded in-range gateway = %s, want 9", u.Free)
	}

	// Three assigned rows inside the ranges leave 10 - 3 - 1 (gateway) = 6.
	// Assigned keeps the base count: rows outside the ranges still exist.
	u = computeUsage(p, &gw, usageCounts{}).withRanges(owned, &gw, usageCounts{Assigned: 3}, false)
	if u.Free.String() != "6" {
		t.Fatalf("free = %s, want 6", u.Free)
	}

	// Ranges can cover the whole usable range: nothing is "not ours".
	full := []addrRange{{First: netip.MustParseAddr("10.0.0.1"), Last: netip.MustParseAddr("10.0.0.254")}}
	u = computeUsage(p, nil, usageCounts{}).withRanges(full, nil, usageCounts{}, false)
	if u.NotOurs.Sign() != 0 || u.Usable.String() != "254" {
		t.Fatalf("full-range usable/not_ours = %s/%s, want 254/0", u.Usable, u.NotOurs)
	}

	// Never negative, even with overlapping inputs that should not happen.
	tiny := p
	if tiny.Bits() > 0 {
		one := []addrRange{{First: netip.MustParseAddr("10.0.0.1"), Last: netip.MustParseAddr("10.0.0.1")}}
		u = computeUsage(tiny, nil, usageCounts{}).withRanges(one, nil, usageCounts{Assigned: 5}, false)
		if u.Free.Sign() < 0 {
			t.Fatalf("free went negative: %s", u.Free)
		}
	}
}

func TestRangeBounds(t *testing.T) {
	usable := usableRange(netip.MustParsePrefix("10.0.0.0/24"))
	first, last := rangeBounds(nil, usable)
	if first != usable.First || last != usable.Last {
		t.Fatalf("no ranges: bounds = %s..%s, want the usable range", first, last)
	}
	owned := []addrRange{
		{First: netip.MustParseAddr("10.0.0.50"), Last: netip.MustParseAddr("10.0.0.60")},
		{First: netip.MustParseAddr("10.0.0.10"), Last: netip.MustParseAddr("10.0.0.19")},
	}
	first, last = rangeBounds(owned, usable)
	if first != netip.MustParseAddr("10.0.0.10") || last != netip.MustParseAddr("10.0.0.60") {
		t.Fatalf("bounds = %s..%s, want 10.0.0.10..10.0.0.60", first, last)
	}
}

func TestAllocateCandidates(t *testing.T) {
	usable := usableRange(netip.MustParsePrefix("10.0.0.0/28"))
	c := allocateCandidates(nil, usable)
	if len(c) != 1 || c[0].First != usable.First || c[0].Last != usable.Last {
		t.Fatalf("no ranges: candidates = %+v, want the usable range", c)
	}
	owned := []addrRange{
		{First: netip.MustParseAddr("10.0.0.5"), Last: netip.MustParseAddr("10.0.0.6")},
		{First: netip.MustParseAddr("10.0.0.10"), Last: netip.MustParseAddr("10.0.0.12")},
	}
	c = allocateCandidates(owned, usable)
	if len(c) != 2 || c[0].Count.String() != "2" || c[1].Count.String() != "3" {
		t.Fatalf("owned: candidates = %+v, want the two ranges", c)
	}
}
