package discovery

import (
	"testing"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestUsableAddr(t *testing.T) {
	cases := map[string]string{ // input -> canonical address ("" = rejected)
		"203.0.113.10/24":      "203.0.113.10",
		"192.0.2.5":            "192.0.2.5",
		"2001:db8::10/64":      "2001:db8::10",
		"::ffff:192.0.2.7":     "192.0.2.7",
		"127.0.0.1/8":          "",
		"::1/128":              "",
		"169.254.10.1/16":      "",
		"fe80::1%eth0/64":      "",
		"ff02::1":              "",
		"224.0.0.251":          "",
		"0.0.0.0":              "",
		"not-an-ip":            "",
		"":                     "",
		"2001:db8::1%vmbr0/64": "2001:db8::1",
		"  198.51.100.1/32  ":  "198.51.100.1",
	}
	for in, want := range cases {
		a, ok := usableAddr(in)
		got := ""
		if ok {
			got = a.String()
		}
		if got != want {
			t.Errorf("usableAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlanIPs(t *testing.T) {
	rep := &reportingAsset{ID: "host"}
	inv := &protocol.Inventory{
		Interfaces: []protocol.NetInterface{
			{Name: "vmbr0", MAC: "AA:BB:CC:00:00:01", Addresses: []string{"192.0.2.10/24", "fe80::1/64"}},
			{Name: "lo", Addresses: []string{"127.0.0.1/8"}},
		},
		Guests: []protocol.Guest{
			{ExternalRef: "pve:c:qemu:101", Type: "qemu", IPAddresses: []string{"192.0.2.101", "192.0.2.10"}, MACAddresses: []string{"BC:24:11:00:00:01"}},
			{ExternalRef: "pve:c:qemu:102", Type: "qemu", IPAddresses: nil},                                                       // unknown: not reconciled
			{ExternalRef: "pve:c:qemu:103", Type: "qemu", IPAddresses: []string{"192.0.2.103"}, MACAddresses: []string{"a", "b"}}, // several NICs
			{ExternalRef: "pve:c:qemu:104", Type: "qemu", IPAddresses: []string{"192.0.2.104"}},                                   // not placed under host
		},
	}
	ids := map[string]string{"pve:c:qemu:101": "g101", "pve:c:qemu:102": "g102", "pve:c:qemu:103": "g103"}

	p := planIPs(rep, inv, true, ids)
	if len(p.Scope) != 3 || p.Scope[0] != "host" || p.Scope[1] != "g101" || p.Scope[2] != "g103" {
		t.Fatalf("scope = %v", p.Scope)
	}
	want := []ipRow{
		{Address: "192.0.2.10", AssetID: "host", Iface: "vmbr0", MAC: "aa:bb:cc:00:00:01"},
		{Address: "192.0.2.101", AssetID: "g101", MAC: "bc:24:11:00:00:01"},
		{Address: "192.0.2.103", AssetID: "g103"},
	}
	if len(p.Rows) != len(want) {
		t.Fatalf("rows = %+v", p.Rows)
	}
	for i := range want {
		if p.Rows[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, p.Rows[i], want[i])
		}
	}

	// Interfaces skipped: the host is neither planned nor scoped.
	p = planIPs(rep, inv, false, ids)
	if len(p.Scope) != 2 || p.Rows[0].AssetID != "g101" || len(p.Rows) != 3 {
		t.Fatalf("without host: scope=%v rows=%+v", p.Scope, p.Rows)
	}
}
