package ipam

import (
	"math/big"
	"net/netip"
	"testing"
)

func gwPtr(t *testing.T, s string) *netip.Addr {
	t.Helper()
	a := mustAddr(t, s)
	return &a
}

func TestComputeUsage(t *testing.T) {
	cases := []struct {
		name     string
		prefix   string
		gateway  string
		counts   usageCounts
		wantSize string
		wantFree string
		wantPct  float64
	}{
		{"empty /24", "10.0.0.0/24", "", usageCounts{}, "256", "254", 0},
		{"gateway not recorded consumes one", "10.0.0.0/24", "10.0.0.1", usageCounts{}, "256", "253", 0.39},
		{"recorded gateway counted once", "10.0.0.0/24", "10.0.0.1",
			usageCounts{Assigned: 1, GatewayRecorded: true}, "256", "253", 0.39},
		{"mixed statuses", "10.0.0.0/24", "10.0.0.1",
			usageCounts{Assigned: 10, Reserved: 5, DHCP: 20, Deprecated: 2}, "256", "216", 14.96},
		{"network and broadcast rows do not consume usable space", "10.0.0.0/24", "",
			usageCounts{Assigned: 3, NetworkRecorded: true, BroadcastRecorded: true}, "256", "253", 0.39},
		{"/30 full", "10.0.0.0/30", "10.0.0.1", usageCounts{Assigned: 1}, "4", "0", 100},
		{"/31 both usable", "10.0.0.0/31", "", usageCounts{Assigned: 1, NetworkRecorded: true}, "2", "1", 50},
		{"/32 full", "10.0.0.5/32", "", usageCounts{Assigned: 1, NetworkRecorded: true, BroadcastRecorded: true}, "1", "0", 100},
		{"/32 empty", "10.0.0.5/32", "", usageCounts{}, "1", "1", 0},
		{"/8", "10.0.0.0/8", "10.0.0.1", usageCounts{Assigned: 1000}, "16777216", "16776213", 0.01},
		{"v6 /64", "2001:db8::/64", "2001:db8::1", usageCounts{Assigned: 3},
			"18446744073709551616", "18446744073709551611", 0},
		{"v6 anycast row does not consume usable space", "2001:db8::/120", "",
			usageCounts{Reserved: 2, NetworkRecorded: true}, "256", "254", 0.39},
		{"v6 /127", "2001:db8::/127", "", usageCounts{Assigned: 2, NetworkRecorded: true}, "2", "0", 100},
		{"v6 /32", "2001:db8::/32", "", usageCounts{},
			"79228162514264337593543950336", "79228162514264337593543950335", 0},
		{"gateway outside usable range ignored", "10.0.0.0/24", "10.0.0.255", usageCounts{}, "256", "254", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gw *netip.Addr
			if c.gateway != "" {
				gw = gwPtr(t, c.gateway)
			}
			u := computeUsage(mustPrefix(t, c.prefix), gw, c.counts).toAPI()
			if u.Size != c.wantSize || u.Free != c.wantFree || u.UtilizationPct != c.wantPct {
				t.Fatalf("usage = size %s free %s pct %v; want size %s free %s pct %v",
					u.Size, u.Free, u.UtilizationPct, c.wantSize, c.wantFree, c.wantPct)
			}
			if u.Assigned != c.counts.Assigned || u.Reserved != c.counts.Reserved ||
				u.DHCP != c.counts.DHCP || u.Deprecated != c.counts.Deprecated {
				t.Fatalf("status counts not carried over: %+v", u)
			}
		})
	}
}

func TestComputeUsageNeverNegative(t *testing.T) {
	// Inconsistent facts (more rows than addresses) must not produce a
	// negative free count.
	u := computeUsage(mustPrefix(t, "10.0.0.0/30"), nil, usageCounts{Assigned: 9})
	if u.Free.Sign() != 0 || u.utilizationPct() != 100 {
		t.Fatalf("free = %s, pct = %v", u.Free, u.utilizationPct())
	}
}

func TestUsageAddAndFamily(t *testing.T) {
	total := newUsageResult()
	total.add(computeUsage(mustPrefix(t, "10.0.0.0/24"), gwPtr(t, "10.0.0.1"), usageCounts{Assigned: 9, DHCP: 3}))
	total.add(computeUsage(mustPrefix(t, "192.168.0.0/30"), nil, usageCounts{Reserved: 1, Deprecated: 1}))
	fam := total.toFamily()
	// usable 254 + 2 = 256, used 13 + 2 = 15 → free 241.
	if fam.Size != "260" || fam.Free != "241" || fam.Assigned != 9 || fam.Reserved != 1 || fam.DHCP != 3 {
		t.Fatalf("family = %+v", fam)
	}
	if fam.UtilizationPct != 5.86 {
		t.Fatalf("pct = %v, want 5.86", fam.UtilizationPct)
	}
	empty := newUsageResult().toFamily()
	if empty.Size != "0" || empty.Free != "0" || empty.UtilizationPct != 0 {
		t.Fatalf("empty family = %+v", empty)
	}
}

func TestUtilizationPctZeroUsable(t *testing.T) {
	u := usageResult{Size: big.NewInt(0), Usable: big.NewInt(0), Free: big.NewInt(0)}
	if u.utilizationPct() != 0 {
		t.Fatal("expected 0 when nothing is usable")
	}
}
