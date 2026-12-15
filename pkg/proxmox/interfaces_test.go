package proxmox

import (
	"context"
	"net/netip"
	"reflect"
	"testing"
)

func TestQemuAgentInterfaces(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	ifaces, err := f.client(t).QemuAgentInterfaces(context.Background(), "pve1", 100)
	if err != nil {
		t.Fatalf("QemuAgentInterfaces: %v", err)
	}
	if len(ifaces) != 4 {
		t.Fatalf("got %d interfaces", len(ifaces))
	}
	lo, ens18 := ifaces[0], ifaces[1]
	if lo.Name != "lo" || lo.MAC != "" || len(lo.Addresses) != 2 {
		t.Errorf("lo = %+v", lo)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.10.21/24"),
		netip.MustParsePrefix("2001:db8:10::21/64"),
		netip.MustParsePrefix("fe80::be24:11ff:fe3a:5f01/64"),
	}
	if ens18.Name != "ens18" || ens18.MAC != "bc:24:11:3a:5f:01" || !reflect.DeepEqual(ens18.Addresses, want) {
		t.Errorf("ens18 = %+v", ens18)
	}
	got := GuestIPAddresses(ifaces)
	wantIPs := []string{"10.0.10.21", "2001:db8:10::21", "192.168.20.21", "172.17.0.1"}
	if !reflect.DeepEqual(got, wantIPs) {
		t.Errorf("GuestIPAddresses = %v, want %v", got, wantIPs)
	}
}

func TestLXCInterfacesBothFormats(t *testing.T) {
	routes := clusteredRoutes()
	routes["/nodes/pve1/lxc/201/interfaces"] = route{fixture: "lxc_interfaces_legacy.json"}
	c := newFakePVE(t, routes).client(t)

	modern, err := c.LXCInterfaces(context.Background(), "pve1", 200)
	if err != nil {
		t.Fatalf("LXCInterfaces: %v", err)
	}
	if got := GuestIPAddresses(modern); !reflect.DeepEqual(got, []string{"10.0.10.53", "2001:db8:10::53"}) {
		t.Errorf("modern IPs = %v", got)
	}
	if modern[1].MAC != "bc:24:11:7e:2a:10" || len(modern[1].Addresses) != 3 {
		t.Errorf("modern eth0 = %+v (inet duplicates must be merged)", modern[1])
	}

	legacy, err := c.LXCInterfaces(context.Background(), "pve1", 201)
	if err != nil {
		t.Fatalf("LXCInterfaces legacy: %v", err)
	}
	if got := GuestIPAddresses(legacy); !reflect.DeepEqual(got, []string{"10.0.10.54"}) {
		t.Errorf("legacy IPs = %v", got)
	}
	if legacy[1].MAC != "bc:24:11:7e:2a:11" || legacy[1].Addresses[0] != netip.MustParsePrefix("10.0.10.54/24") {
		t.Errorf("legacy eth0 = %+v", legacy[1])
	}
}

func TestIsUsableGuestIP(t *testing.T) {
	for in, want := range map[string]bool{
		"10.0.0.1": true, "203.0.113.7": true, "2001:db8::1": true, "fd00::1": true,
		"127.0.0.1": false, "::1": false, "169.254.1.1": false, "fe80::1": false,
		"0.0.0.0": false, "::": false, "224.0.0.1": false, "ff02::1": false,
	} {
		if got := IsUsableGuestIP(netip.MustParseAddr(in)); got != want {
			t.Errorf("IsUsableGuestIP(%s) = %v, want %v", in, got, want)
		}
	}
	if IsUsableGuestIP(netip.Addr{}) {
		t.Error("zero Addr must not be usable")
	}
}

func TestAddressParsingEdgeCases(t *testing.T) {
	gi := wireAgentInterface{
		Name: "eth0", HardwareAddress: "BC-24-11-00-00-01",
		IPAddresses: []wireIPAddress{
			{Address: "10.0.0.5", Prefix: 99},        // invalid prefix -> full length
			{Address: "fe80::1%eth0", Prefix: 64},    // zone stripped
			{Address: "::ffff:10.0.0.6", Prefix: 24}, // v4-mapped unmapped
			{Address: "not-an-ip", Prefix: 24},
			{Address: "10.0.0.5", Prefix: 24}, // duplicate address
		},
	}.toInterface()
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.5/32"),
		netip.MustParsePrefix("fe80::1/64"),
		netip.MustParsePrefix("10.0.0.6/24"),
	}
	if gi.MAC != "bc:24:11:00:00:01" || !reflect.DeepEqual(gi.Addresses, want) {
		t.Errorf("interface = %+v", gi)
	}
	if GuestIPAddresses(nil) == nil {
		t.Error("GuestIPAddresses must never return nil")
	}
}
