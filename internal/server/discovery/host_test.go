package discovery

import (
	"testing"

	"github.com/infradash/infradash/pkg/protocol"
)

func hostInventory() *protocol.Inventory {
	return &protocol.Inventory{
		Host: protocol.HostInfo{
			Hostname: "pve1", OS: "linux", Platform: "debian", PlatformVersion: "12.5",
			CPUModel: "AMD EPYC 7302", CPUCores: 16, CPUThreads: 32, MemoryTotal: 128 << 30,
		},
		Filesystems: []protocol.Filesystem{
			{Mountpoint: "/", Total: 100 << 30}, {Mountpoint: "/data", Total: 900 << 30},
			{Mountpoint: "/data", Total: 900 << 30}, // duplicate mount must not count twice
		},
		Hypervisor: "proxmox",
		Proxmox:    &protocol.ProxmoxInfo{ClusterID: "lab", Node: "pve1"},
	}
}

func TestMergeHostFactsDiscovered(t *testing.T) {
	old := 4
	cur := hostFacts{Hostname: "old", OS: "debian 11", CPUCores: &old}
	next := mergeHostFacts(cur, "agent", hostInventory(), true)
	if next.Hostname != "pve1" || next.OS != "debian 12.5" || next.CPUModel != "AMD EPYC 7302" {
		t.Fatalf("text facts not overwritten: %+v", next)
	}
	if *next.CPUCores != 32 || *next.MemoryBytes != 128<<30 || *next.DiskBytes != 1000<<30 {
		t.Fatalf("numeric facts: cores=%d mem=%d disk=%d", *next.CPUCores, *next.MemoryBytes, *next.DiskBytes)
	}
	if next.Hypervisor != "proxmox" || next.ExternalRef == nil || *next.ExternalRef != "pve:lab:node:pve1" {
		t.Fatalf("proxmox identity: %+v", next)
	}
}

func TestMergeHostFactsManualOnlyFillsEmpty(t *testing.T) {
	mem := int64(1)
	ref := "pve:other:node:x"
	cur := hostFacts{Hostname: "custom", CPUModel: "", MemoryBytes: &mem, Hypervisor: "kvm", ExternalRef: &ref}
	next := mergeHostFacts(cur, "manual", hostInventory(), true)
	if next.Hostname != "custom" || *next.MemoryBytes != 1 {
		t.Fatalf("user values overwritten: %+v", next)
	}
	if next.CPUModel != "AMD EPYC 7302" || next.OS != "debian 12.5" || *next.CPUCores != 32 {
		t.Fatalf("empty fields not filled: %+v", next)
	}
	if *next.ExternalRef != ref {
		t.Fatalf("existing external_ref replaced: %s", *next.ExternalRef)
	}
	if next.Hypervisor != "proxmox" {
		t.Fatalf("detected hypervisor not applied: %q", next.Hypervisor)
	}
}

func TestMergeHostFactsUnknownValuesKeepCurrent(t *testing.T) {
	disk := int64(5)
	cur := hostFacts{Hostname: "h", OS: "ubuntu 24.04", DiskBytes: &disk}
	inv := &protocol.Inventory{} // collector returned nothing
	next := mergeHostFacts(cur, "agent", inv, true)
	if !next.equal(cur) {
		t.Fatalf("empty report changed facts: %+v", next)
	}
	// Filesystems skipped: disk_bytes is not recomputed.
	inv = hostInventory()
	if next = mergeHostFacts(cur, "agent", inv, false); *next.DiskBytes != 5 {
		t.Fatalf("disk recomputed without filesystems: %d", *next.DiskBytes)
	}
}

func TestReportedOSFallback(t *testing.T) {
	if got := reportedOS(protocol.HostInfo{OS: "linux"}); got != "linux" {
		t.Errorf("fallback = %q", got)
	}
	if got := reportedOS(protocol.HostInfo{Platform: "ubuntu"}); got != "ubuntu" {
		t.Errorf("platform only = %q", got)
	}
}

func TestProxmoxNodeRef(t *testing.T) {
	inv := hostInventory()
	if got := proxmoxNodeRef(inv); got != "pve:lab:node:pve1" {
		t.Errorf("ref = %q", got)
	}
	inv.Proxmox = nil
	if got := proxmoxNodeRef(inv); got != "" {
		t.Errorf("nil proxmox info gave %q", got)
	}
	inv = hostInventory()
	inv.Hypervisor = ""
	if got := proxmoxNodeRef(inv); got != "" {
		t.Errorf("non-proxmox host gave %q", got)
	}
}
