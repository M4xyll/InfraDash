package discovery

import (
	"testing"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestReportedGuestsFiltersAndSorts(t *testing.T) {
	list := []protocol.Guest{
		{ExternalRef: "pve:c:qemu:200", Type: "qemu"},
		{ExternalRef: "pve:c:qemu:9000", Type: "qemu", Template: true},
		{ExternalRef: "pve:c:lxc:101", Type: "lxc"},
		{ExternalRef: "pve:c:qemu:200", Type: "qemu"},    // duplicate
		{ExternalRef: "docker:abc", Type: "qemu"},        // not a guest ref
		{ExternalRef: "pve:c:qemu:300", Type: "openvz"},  // unknown type
		{ExternalRef: "pve:c:lxc:301", Type: "qemu"},     // type/ref mismatch
		{ExternalRef: "  pve:c:qemu:150 ", Type: "QEMU"}, // trimmed, case-insensitive type
		{ExternalRef: "", Type: "qemu"},
	}
	got := reportedGuests(list)
	want := []string{"pve:c:lxc:101", "pve:c:qemu:150", "pve:c:qemu:200"}
	if len(got) != len(want) {
		t.Fatalf("got %d guests: %+v", len(got), got)
	}
	for i, g := range got {
		if g.ExternalRef != want[i] {
			t.Errorf("guest %d = %q, want %q", i, g.ExternalRef, want[i])
		}
	}
}

func TestDesiredGuest(t *testing.T) {
	loc := "loc-1"
	rep := &reportingAsset{ID: "node-1", LocationID: &loc}
	g := desiredGuest(rep, protocol.Guest{ExternalRef: "pve:c:lxc:101", Type: "lxc", VMID: 101, CPUs: 2,
		MemoryMax: 1 << 30, State: "running", OSType: "debian"})
	if g.Kind != "vm" || g.Subtype != "lxc" || g.Source != "proxmox" || *g.ParentID != "node-1" ||
		*g.LocationID != "loc-1" || g.Name != "CT 101" || g.OS != "Debian" || *g.CPUCores != 2 ||
		*g.MemoryBytes != 1<<30 || g.DiskBytes != nil || g.State != "running" {
		t.Fatalf("unexpected desired guest: %+v", g)
	}
	if q := desiredGuest(rep, protocol.Guest{Type: "qemu", VMID: 7, Name: "web"}); q.Subtype != "vm" || q.Name != "web" {
		t.Fatalf("qemu guest: %+v", q)
	}
}

func TestMergeGuest(t *testing.T) {
	oldParent, newParent := "node-a", "node-b"
	cpu, mem := 2, int64(1<<30)
	newCPU, newMem, newDisk := 4, int64(2<<30), int64(10<<30)
	cur := childAsset{ID: "g", Kind: "vm", Source: "proxmox", ParentID: &oldParent, Name: "renamed by user",
		OS: "", CPUCores: &cpu, MemoryBytes: &mem, State: "running"}
	want := childAsset{ParentID: &newParent, Name: "pve name", OS: "Linux", CPUCores: &newCPU,
		MemoryBytes: &newMem, DiskBytes: &newDisk, State: "stopped"}

	next := mergeGuest(cur, want)
	if *next.ParentID != "node-b" || next.State != "stopped" || next.Name != "renamed by user" ||
		*next.CPUCores != 4 || *next.MemoryBytes != 2<<30 || *next.DiskBytes != 10<<30 || next.OS != "Linux" {
		t.Fatalf("discovered guest merge: %+v", next)
	}

	cur.OS = "Ubuntu 24.04"
	if next = mergeGuest(cur, want); next.OS != "Ubuntu 24.04" {
		t.Fatalf("os overwritten: %q", next.OS)
	}

	// Manual asset, or asset with its own agent: facts only fill empty fields.
	for _, c := range []childAsset{{Source: "manual"}, {Source: "proxmox", HasAgent: true}} {
		cur.Source, cur.HasAgent = c.Source, c.HasAgent
		next = mergeGuest(cur, want)
		if *next.CPUCores != 2 || *next.MemoryBytes != 1<<30 || *next.DiskBytes != 10<<30 {
			t.Fatalf("source=%s agent=%v: %+v", c.Source, c.HasAgent, next)
		}
	}

	// Empty reported state keeps the current one.
	want.State = ""
	if next = mergeGuest(cur, want); next.State != "running" {
		t.Fatalf("state erased: %q", next.State)
	}
}

func TestGuestOS(t *testing.T) {
	cases := map[[2]string]string{
		{"qemu", "l26"}: "Linux", {"qemu", "win11"}: "Windows 11", {"lxc", "alpine"}: "Alpine Linux",
		{"qemu", "other"}: "", {"lxc", "unmanaged"}: "", {"qemu", ""}: "", {"lxc", "Exotic"}: "exotic",
	}
	for in, want := range cases {
		if got := guestOS(in[0], in[1]); got != want {
			t.Errorf("guestOS(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}
