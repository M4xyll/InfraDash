package proxmox

import (
	"net/netip"
	"testing"
)

func TestClusterIDFor(t *testing.T) {
	tests := []struct {
		cluster, local string
		nodes          []Node
		want           string
		wantErr        bool
	}{
		{cluster: "my cluster", want: "my_cluster"},
		{local: "pve", want: "standalone-pve"},
		{nodes: []Node{{Name: "solo"}}, want: "standalone-solo"},
		{nodes: []Node{{Name: "a"}, {Name: "b"}}, wantErr: true},
		{wantErr: true},
	}
	for _, tt := range tests {
		got, err := clusterIDFor(tt.cluster, tt.local, tt.nodes)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("clusterIDFor(%q, %q, %v) = %q, %v", tt.cluster, tt.local, tt.nodes, got, err)
		}
	}
}

func TestStorageIndexFallback(t *testing.T) {
	ix := newStorageIndex()
	ix.add("pve1", "ceph", true)
	ix.add("pve1", "local-lvm", false)
	tests := map[[2]string]string{
		{"pve1", "ceph"}:      "pve:c:storage:shared:ceph",
		{"pve1", "local-lvm"}: "pve:c:storage:pve1:local-lvm",
		{"pve2", "ceph"}:      "pve:c:storage:shared:ceph", // pve2 listing failed: cluster-wide knowledge
		{"pve2", "unknown"}:   "pve:c:storage:pve2:unknown",
	}
	for in, want := range tests {
		if got := ix.ref("c", in[0], in[1]); got != want {
			t.Errorf("ref(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestBuildGuestDefaults(t *testing.T) {
	g := buildGuest(t.Context(), nil, "c", Resource{Type: GuestTypeLXC, VMID: 300, Status: "stopped", MaxCPU: 0.5}, newStorageIndex(), DiscoverOptions{}, &guestIssues{})
	if g.Name != "CT 300" || g.CPUs != 1 || g.ExternalRef != "pve:c:lxc:300" {
		t.Errorf("guest = %+v", g)
	}
	if g.Tags == nil || g.MACAddresses == nil || g.IPAddresses == nil || g.Disks == nil {
		t.Error("lists must be non-nil")
	}
	if defaultGuestName(GuestTypeQemu, 7) != "VM 7" {
		t.Error("qemu default name")
	}
}

func TestApplyGuestConfigFillsMissingValues(t *testing.T) {
	g := baseGuest("c", Resource{Type: GuestTypeQemu, VMID: 1, Node: "n"})
	applyGuestConfig(&g, &GuestConfig{
		Name: "from-config", Cores: 2, Sockets: 2, MemoryBytes: 1 << 30, Tags: []string{"t"}, Template: true,
		Nets:  []NetDevice{{MAC: "aa:bb:cc:dd:ee:ff"}, {MAC: "aa:bb:cc:dd:ee:ff"}, {MAC: ""}},
		Disks: []DiskDevice{{Key: "scsi0", Volume: "/dev/sdb", SizeBytes: 10}},
	}, "c", "n", newStorageIndex())
	if g.Name != "from-config" || g.CPUs != 4 || g.MemoryMax != 1<<30 || !g.Template || g.DiskMax != 10 ||
		len(g.Tags) != 1 || len(g.MACAddresses) != 1 || len(g.Disks) != 0 {
		t.Errorf("guest = %+v", g)
	}
}

func TestParseCIDROrAddr(t *testing.T) {
	for in, want := range map[string]netip.Prefix{
		"10.0.0.1/24":  netip.MustParsePrefix("10.0.0.1/24"),
		"10.0.0.1":     netip.MustParsePrefix("10.0.0.1/32"),
		"2001:db8::1":  netip.MustParsePrefix("2001:db8::1/128"),
		"fe80::1%eth0": netip.MustParsePrefix("fe80::1/128"),
		"garbage":      {},
		"10.0.0.1/99":  {},
		"":             {},
	} {
		if got := parseCIDROrAddr(in); got != want {
			t.Errorf("parseCIDROrAddr(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestLiveCounters(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	c := f.client(t)
	live, at, err := LiveCounters(t.Context(), c, "homelab", "pve1")
	if err != nil {
		t.Fatalf("LiveCounters: %v", err)
	}
	if len(live) != 3 || live[0].Ref != "pve:homelab:qemu:100" || at.IsZero() {
		t.Errorf("live = %+v at %v (pve1 non-template guests: 100, 101, 200)", live, at)
	}
	if f.hitCount("/version") != 0 || f.hitCount("/nodes/pve1/storage") != 0 {
		t.Error("LiveCounters must only call /cluster/resources")
	}
	if _, _, err := LiveCounters(t.Context(), c, "", ""); err == nil {
		t.Error("empty cluster id must be rejected")
	}
	if _, _, err := LiveCounters(t.Context(), c, "homelab", "bad/node"); err == nil {
		t.Error("invalid node must be rejected")
	}
	if _, _, err := LiveCounters(t.Context(), nil, "homelab", ""); err == nil {
		t.Error("nil client must be rejected")
	}
}
