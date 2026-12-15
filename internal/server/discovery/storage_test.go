package discovery

import (
	"testing"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestPoolType(t *testing.T) {
	cases := map[string]string{
		"zfs": "zfs", "lvm-thin": "lvm-thin", "zfspool": "zfs", "lvmthin": "lvm-thin", "rbd": "ceph",
		"glusterfs": "other", "": "other", " NFS ": "nfs", "esxi": "other",
	}
	for in, want := range cases {
		if got := poolType(in); got != want {
			t.Errorf("poolType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPoolRows(t *testing.T) {
	loc := "loc"
	rep := &reportingAsset{ID: "11111111-1111-4111-8111-111111111111", LocationID: &loc}
	rows := poolRows(rep, binding{Cluster: "c", Node: "pve1"}, []protocol.StoragePool{
		{ExternalRef: "zfs:tank", Name: "tank", Type: "zfs", Total: 10, Used: 4, Enabled: true},
		{ExternalRef: "pve:c:storage:pve1:local-lvm", Name: "local-lvm", Type: "lvmthin", Content: []string{"images", ""}},
		{ExternalRef: "pve:c:storage:shared:nfs", Name: "", Type: "nfs", Shared: true},
		{ExternalRef: "pve:c:storage:shared:nfs"}, // duplicate
		{ExternalRef: ""},
		{ExternalRef: "pve:c:storage:pve2:local-lvm"},  // another node's local storage
		{ExternalRef: "pve:other:storage:shared:nfs"},  // another cluster
		{ExternalRef: "pve:c:qemu:101", Name: "bogus"}, // not a storage reference
	})
	if len(rows) != 3 {
		t.Fatalf("got %d rows: %+v", len(rows), rows)
	}
	if unbound := poolRows(rep, binding{}, []protocol.StoragePool{
		{ExternalRef: "zfs:tank"}, {ExternalRef: "pve:c:storage:shared:nfs"},
	}); len(unbound) != 1 || unbound[0].Source != "agent" {
		t.Fatalf("an unbound reporter only keeps its host-local pools: %+v", unbound)
	}
	byRef := map[string]poolRow{}
	for _, r := range rows {
		byRef[r.Ref] = r
	}
	zfs, ok := byRef["agent:"+rep.ID+":zfs:tank"]
	if !ok || zfs.Source != "agent" || zfs.AssetID == nil || *zfs.AssetID != rep.ID || zfs.Type != "zfs" {
		t.Fatalf("zfs pool not namespaced/owned: %+v", byRef)
	}
	lvm := byRef["pve:c:storage:pve1:local-lvm"]
	if lvm.Source != "proxmox" || lvm.AssetID == nil || lvm.Type != "lvm-thin" || len(lvm.Content) != 1 {
		t.Fatalf("local pve pool: %+v", lvm)
	}
	nfs := byRef["pve:c:storage:shared:nfs"]
	if nfs.AssetID != nil || !nfs.Shared || nfs.Name != "nfs" || nfs.Content == nil {
		t.Fatalf("shared pool must be ownerless: %+v", nfs)
	}
}

func TestDisks(t *testing.T) {
	if got := diskName(protocol.GuestDisk{Name: "scsi0", Volume: "local-lvm:vm-101-disk-0"}); got != "vm-101-disk-0" {
		t.Errorf("diskName = %q", got)
	}
	if got := diskName(protocol.GuestDisk{Name: "rootfs"}); got != "rootfs" {
		t.Errorf("diskName fallback = %q", got)
	}
	disks := reportedDisks("a", binding{Cluster: "c", Node: "n"}, []protocol.Guest{
		{ExternalRef: "pve:c:qemu:1", Disks: []protocol.GuestDisk{
			{ExternalRef: "pve:c:disk:local-lvm:vm-1-disk-1", StorageRef: "pve:c:storage:n:local-lvm"},
			{ExternalRef: "pve:c:disk:local-lvm:vm-1-disk-0", StorageRef: "pve:c:storage:n:local-lvm"},
			{ExternalRef: "pve:c:disk:x", StorageRef: ""}, // no pool: skipped
		}},
		{ExternalRef: "pve:c:qemu:2", Disks: []protocol.GuestDisk{
			{ExternalRef: "pve:c:disk:local-lvm:vm-1-disk-0", StorageRef: "pve:c:storage:n:local-lvm"}, // dup
			{ExternalRef: "disk:raw", StorageRef: "zfs:tank"},
			{ExternalRef: "pve:x:disk:ceph:vm-2-disk-0", StorageRef: "pve:x:storage:shared:ceph"},      // other cluster
			{ExternalRef: "pve:c:disk:local-lvm:vm-2-disk-1", StorageRef: "pve:c:storage:m:local-lvm"}, // other node's pool
		}},
	})
	if len(disks) != 3 || disks[0].Ref != "agent:a:disk:raw" || disks[0].PoolRef != "agent:a:zfs:tank" ||
		disks[1].Ref != "pve:c:disk:local-lvm:vm-1-disk-0" || disks[1].GuestRef != "pve:c:qemu:1" {
		t.Fatalf("unexpected disks: %+v", disks)
	}
}
