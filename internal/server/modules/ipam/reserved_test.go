package ipam

import (
	"fmt"
	"net/netip"
	"sort"
	"testing"
)

func dumpReserved(r reservedAddrs) string {
	keys := make([]netip.Addr, 0, len(r))
	for a := range r {
		keys = append(keys, a)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].Less(keys[j]) })
	out := ""
	for _, a := range keys {
		out += fmt.Sprintf("%s=%s ", a, r[a])
	}
	return out
}

func TestReservedPositions(t *testing.T) {
	parent := mustPrefix(t, "10.20.0.0/24")
	nested := []subnetReserve{
		{Prefix: mustPrefix(t, "10.20.0.0/29"), Gateway: gwPtr(t, "10.20.0.1")},
		{Prefix: mustPrefix(t, "10.20.0.8/29")},
		{Prefix: mustPrefix(t, "10.20.0.16/31"), Gateway: gwPtr(t, "10.20.0.16")},  // RFC 3021: only the gateway
		{Prefix: mustPrefix(t, "10.20.0.40/32")},                                   // single host: nothing
		{Prefix: mustPrefix(t, "10.20.0.0/24")},                                    // not strictly nested: ignored
		{Prefix: mustPrefix(t, "10.21.0.0/29"), Gateway: gwPtr(t, "10.21.0.1")},    // outside: ignored
		{Prefix: mustPrefix(t, "2001:db8::/64"), Gateway: gwPtr(t, "2001:db8::1")}, // other family: ignored
	}
	got := reservedPositions(parent, gwPtr(t, "10.20.0.254"), nested)
	want := "10.20.0.0=network 10.20.0.1=gateway 10.20.0.7=broadcast 10.20.0.8=network 10.20.0.15=broadcast " +
		"10.20.0.16=gateway 10.20.0.254=gateway 10.20.0.255=broadcast "
	if d := dumpReserved(got); d != want {
		t.Fatalf("reserved = %s\nwant       %s", d, want)
	}

	// IPv6: the subnet-router anycast address of nested subnets is reserved too.
	v6 := reservedPositions(mustPrefix(t, "2001:db8::/48"), nil, []subnetReserve{
		{Prefix: mustPrefix(t, "2001:db8:0:1::/64"), Gateway: gwPtr(t, "2001:db8:0:1::1")},
		{Prefix: mustPrefix(t, "2001:db8:0:2::/127")},
	})
	if d := dumpReserved(v6); d != "2001:db8::=network 2001:db8:0:1::=network 2001:db8:0:1::1=gateway " {
		t.Fatalf("v6 reserved = %s", d)
	}

	// A walk of the parent skips them all.
	r := usableRange(parent)
	free, err := firstFree(r, 6, sliceSource(nil), got)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(strs(free)) != "[10.20.0.2 10.20.0.3 10.20.0.4 10.20.0.5 10.20.0.6 10.20.0.9]" {
		t.Fatalf("free = %v", strs(free))
	}
}
