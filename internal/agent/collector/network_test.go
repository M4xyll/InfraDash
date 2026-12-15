package collector

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestIsVirtualInterface(t *testing.T) {
	tests := []struct {
		name      string
		hasDevice bool
		want      bool
	}{
		{"eth0", true, false},
		{"enp8s0", true, false},
		{"eno1", true, false},
		{"wlp9s0", true, false},
		{"lo", true, true},
		{"eth0.100", false, true}, // VLAN: no device
		{"vmbr0", false, true},
		{"vmbr0", true, true}, // pattern wins even if sysfs looks physical
		{"bond0", false, true},
		{"veth4aa0bff", false, true},
		{"docker0", false, true},
		{"br-869882983a14", false, true},
		{"tap101i0", false, true},
		{"fwpr101p0", false, true},
		{"fwln101i0", false, true},
		{"fwbr101i0", false, true},
		{"virbr0", false, true},
		{"wg0", false, true},
		{"tailscale0", false, true},
		{"vnet3", true, true},
	}
	for _, tt := range tests {
		if got := IsVirtualInterface(tt.name, tt.hasDevice); got != tt.want {
			t.Errorf("IsVirtualInterface(%q, %v) = %v, want %v", tt.name, tt.hasDevice, got, tt.want)
		}
	}
}

// fakeSysfs builds a /sys/class/net tree.
func fakeSysfs(t *testing.T) sysfs {
	t.Helper()
	root := t.TempDir()
	mk := func(parts ...string) {
		if err := os.MkdirAll(filepath.Join(append([]string{root, "class/net"}, parts...)...), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, file, content string) {
		if err := os.WriteFile(filepath.Join(root, "class/net", name, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("eno1", "device")
	write("eno1", "speed", "1000\n")
	mk("vmbr0", "brif", "eno1")
	mk("vmbr0", "brif", "tap100i0")
	mk("vmbr0", "brif", "fwpr101p0")
	write("vmbr0", "speed", "-1\n")
	mk("vmbr1", "brif", "tap200i0")
	mk("tap100i0")
	return sysfs{root: root}
}

func TestSysfsHelpers(t *testing.T) {
	s := fakeSysfs(t)
	if !s.hasDevice("eno1") || s.hasDevice("vmbr0") || s.hasDevice("../eno1") {
		t.Fatal("hasDevice")
	}
	if got := s.bridgePorts("vmbr0"); !reflect.DeepEqual(got, []string{"eno1", "fwpr101p0", "tap100i0"}) {
		t.Fatalf("bridgePorts = %v", got)
	}
	if s.bridgePorts("eno1") != nil {
		t.Fatal("eno1 is not a bridge")
	}
	if s.speedMbps("eno1") != 1000 || s.speedMbps("vmbr0") != 0 || s.speedMbps("missing") != 0 {
		t.Fatal("speedMbps")
	}
}

func TestResolveUplinks(t *testing.T) {
	s := fakeSysfs(t)
	tests := []struct {
		routes []string
		want   []string
	}{
		{[]string{"vmbr0"}, []string{"eno1"}},                   // bridge → its outward port
		{[]string{"vmbr1"}, []string{"vmbr1"}},                  // only guest ports: keep the bridge
		{[]string{"eno1"}, []string{"eno1"}},                    // plain NIC
		{[]string{"vmbr0", "eno1"}, []string{"eno1"}},           // de-duplicated
		{[]string{"wlan0", "vmbr0"}, []string{"wlan0", "eno1"}}, // several default routes
		{nil, nil},
	}
	for _, tt := range tests {
		if got := ResolveUplinks(tt.routes, s.bridgePorts); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ResolveUplinks(%v) = %v, want %v", tt.routes, got, tt.want)
		}
	}
}

func TestCounterRate(t *testing.T) {
	tests := []struct {
		prev, cur uint64
		elapsed   time.Duration
		want      uint64
	}{
		{1000, 2250, time.Second, 10_000},               // 1250 B/s = 10 kb/s
		{0, 125_000_000, 10 * time.Second, 100_000_000}, // 100 Mb/s
		{5000, 100, time.Second, 0},                     // counter reset / wrap
		{4294967000, 200, 10 * time.Second, 0},          // 32-bit wrap
		{100, 200, 0, 0},                                // no interval
		{100, 200, -time.Second, 0},                     // clock going backwards
		{100, 100, time.Second, 0},
	}
	for _, tt := range tests {
		if got := CounterRate(tt.prev, tt.cur, tt.elapsed); got != tt.want {
			t.Errorf("CounterRate(%d, %d, %v) = %d, want %d", tt.prev, tt.cur, tt.elapsed, got, tt.want)
		}
	}
	if got := CounterRate(0, ^uint64(0), time.Nanosecond); got != ^uint64(0) {
		t.Errorf("overflow not saturated: %d", got)
	}
}

func TestCPUPercent(t *testing.T) {
	if got := cpuPercent(cpuTimes{busy: 10, total: 100}, cpuTimes{busy: 35, total: 200}); got != 25 {
		t.Fatalf("got %v", got)
	}
	if got := cpuPercent(cpuTimes{busy: 10, total: 100}, cpuTimes{busy: 5, total: 90}); got != 0 {
		t.Fatalf("backwards counters: %v", got)
	}
	if got := cpuPercent(cpuTimes{busy: 0, total: 100}, cpuTimes{busy: 500, total: 200}); got != 100 {
		t.Fatalf("not clamped: %v", got)
	}
}

func TestCapInterfaces(t *testing.T) {
	var list []protocol.NetInterface
	for i := 0; i < 300; i++ {
		list = append(list, protocol.NetInterface{Name: fmt.Sprintf("veth%03d", i), IsVirtual: true})
	}
	list = append(list, protocol.NetInterface{Name: "zz-uplink", IsUplink: true}, protocol.NetInterface{Name: "zphys"})
	got := capInterfaces(list, protocol.MaxInterfaces)
	if len(got) != protocol.MaxInterfaces {
		t.Fatalf("len = %d", len(got))
	}
	names := map[string]bool{}
	for _, i := range got {
		names[i.Name] = true
	}
	if !names["zz-uplink"] || !names["zphys"] {
		t.Fatal("uplink/physical interfaces must survive the cap")
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Name > got[i].Name {
			t.Fatal("result not sorted by name")
		}
	}
}

func TestNormalizeMAC(t *testing.T) {
	if normalizeMAC("AA-BB-CC-DD-EE-FF") != "aa:bb:cc:dd:ee:ff" || normalizeMAC("00:00:00:00:00:00") != "" {
		t.Fatal("normalizeMAC")
	}
}

func TestAddressFacts(t *testing.T) {
	ifaces := []protocol.NetInterface{
		{Name: "eth0", MAC: "52:54:00:aa:bb:cc", Addresses: []string{"203.0.113.10/24", "fe80::1/64", "2001:db8::10/64"}},
		{Name: "vmbr0", MAC: "52:54:00:aa:bb:cd", IsVirtual: true, IsUplink: true, Addresses: []string{"198.51.100.2/24"}},
		{Name: "docker0", MAC: "02:42:ac:11:00:01", IsVirtual: true, Addresses: []string{"172.17.0.1/16", "203.0.113.10/24"}},
		{Name: "bad", Addresses: []string{"nope", "127.0.0.1/8", "224.0.0.1"}},
	}
	macs, ips := AddressFacts(ifaces)
	if !reflect.DeepEqual(macs, []string{"52:54:00:aa:bb:cc", "52:54:00:aa:bb:cd"}) {
		t.Errorf("macs = %v", macs)
	}
	if !reflect.DeepEqual(ips, []string{"172.17.0.1", "198.51.100.2", "2001:db8::10", "203.0.113.10"}) {
		t.Errorf("ips = %v", ips)
	}
}
