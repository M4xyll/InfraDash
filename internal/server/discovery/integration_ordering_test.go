package discovery_test

import (
	"context"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/pkg/protocol"
)

// TestLiveMigrationSourceReportsFirst is RF-07: the source node's inventory
// (guest gone) arrives before the destination's. The guest must not be
// marked missing (a false DOWN) while the destination has not reported yet.
func TestLiveMigrationSourceReportsFirst(t *testing.T) {
	e := newEnv(t)
	pve1, pve2 := e.server("pve1", "agent", nil), e.server("pve2", "agent", nil)
	inv1, inv2 := nodeInventory("pve1"), nodeInventory("pve2")
	g := qemu(101, "web", "running")
	g.Disks = []protocol.GuestDisk{{ExternalRef: protocol.ProxmoxDiskRef(cluster, "ceph:vm-101-disk-0"),
		StorageRef: storageRef("", "ceph", true), Volume: "ceph:vm-101-disk-0", SizeBytes: 1 << 30}}
	ceph := protocol.StoragePool{ExternalRef: storageRef("", "ceph", true), Name: "ceph", Type: "rbd", Shared: true, Total: 1 << 40}
	inv1.Guests, inv1.StoragePools = []protocol.Guest{g}, []protocol.StoragePool{ceph}
	inv2.StoragePools = []protocol.StoragePool{ceph}
	e.apply(pve1, inv1, discovery.ApplyOptions{})
	e.apply(pve2, inv2, discovery.ApplyOptions{})
	vm := e.byRef(guestRef("qemu", 101))
	e.drain()

	// pve1 no longer lists the guest; pve2's live reports do not touch it.
	inv1.Guests = []protocol.Guest{}
	res := e.apply(pve1, inv1, discovery.ApplyOptions{})
	if len(res.Updated) != 0 {
		t.Fatalf("source inventory changed assets within the grace period: %+v", res)
	}
	if err := e.rec.ApplyGuestReports(e.ctx, pve2, []protocol.GuestReport{{ExternalRef: g.ExternalRef, State: "running"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := e.asset(vm.ID); got.State != "running" || *got.ParentID != pve1 {
		t.Fatalf("migrating guest = %q under %s, want running under the source", got.State, *got.ParentID)
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations WHERE asset_id = $1`, vm.ID); n != 1 {
		t.Fatal("migrating guest lost its disks")
	}

	// pve1 reports again (another change) before pve2: still within grace.
	e.apply(pve1, inv1, discovery.ApplyOptions{})
	if st := e.asset(vm.ID).State; st != "running" {
		t.Fatalf("state = %q before the grace period ended", st)
	}

	// pve2's inventory adopts it and ends the grace period.
	inv2.Guests = []protocol.Guest{g}
	e.apply(pve2, inv2, discovery.ApplyOptions{})
	e.expireAbsence() // no-op: the adoption cleared it
	e.apply(pve1, inv1, discovery.ApplyOptions{})
	got := e.asset(vm.ID)
	if got.State != "running" || *got.ParentID != pve2 {
		t.Fatalf("after adoption: %q under %s, want running under pve2", got.State, *got.ParentID)
	}
	if n := e.count(`SELECT count(*) FROM assets WHERE id = $1 AND absent_since IS NULL`, vm.ID); n != 1 {
		t.Fatal("adopted guest still in an absence grace period")
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations WHERE asset_id = $1`, vm.ID); n != 1 {
		t.Fatal("migrated guest's allocation lost")
	}

	// A guest that really disappeared is marked missing once the grace is over.
	inv2.Guests = []protocol.Guest{}
	e.apply(pve2, inv2, discovery.ApplyOptions{})
	e.expireAbsence()
	e.apply(pve2, inv2, discovery.ApplyOptions{})
	if st := e.asset(vm.ID).State; st != "missing" {
		t.Fatalf("vanished guest state = %q, want missing", st)
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations WHERE asset_id = $1`, vm.ID); n != 0 {
		t.Fatal("missing guest kept its allocations")
	}
}

// TestInventoryTakesTheIPAMLinkLock is RF-04: an inventory recording an
// address waits for a concurrent subnet change (exclusive IPAM link lock)
// instead of failing on a deleted subnet or linking to a stale parent.
func TestInventoryTakesTheIPAMLinkLock(t *testing.T) {
	e := newEnv(t)
	srv := e.server("host-a", "agent", nil)
	parent := e.subnet("10.0.0.0/16")
	doomed := e.subnet("10.0.1.0/24")
	inv := func(addr string) *protocol.Inventory {
		return &protocol.Inventory{
			Host:       protocol.HostInfo{Hostname: "host-a"},
			Interfaces: []protocol.NetInterface{{Name: "eth0", Addresses: []string{addr}, IsUp: true}},
		}
	}
	// race runs fn in an uncommitted IPAM transaction holding the exclusive
	// link lock, applies inv concurrently, then commits.
	race := func(in *protocol.Inventory, fn func(tx db.Querier)) error {
		t.Helper()
		tx, err := e.pool.Begin(e.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if err := db.LockIPAMLinksExclusive(e.ctx, tx); err != nil {
			t.Fatal(err)
		}
		fn(tx)
		done := make(chan error, 1)
		go func() {
			_, err := e.rec.ApplyInventory(context.Background(), srv, in, discovery.ApplyOptions{Reporter: discovery.SourceAgent})
			done <- err
		}()
		select {
		case err := <-done:
			t.Fatalf("inventory did not wait for the subnet change (err=%v)", err)
		case <-time.After(300 * time.Millisecond):
		}
		if err := tx.Commit(e.ctx); err != nil {
			t.Fatal(err)
		}
		return <-done
	}
	mustExec := func(q db.Querier, sql string, args ...any) {
		t.Helper()
		if _, err := q.Exec(e.ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	// (a) Subnet deleted concurrently: the inventory is applied, the address
	// falls back to the parent subnet.
	err := race(inv("10.0.1.10/24"), func(tx db.Querier) { mustExec(tx, `DELETE FROM ip_subnets WHERE id = $1`, doomed) })
	if err != nil {
		t.Fatalf("inventory failed on a concurrently deleted subnet: %v", err)
	}
	var linked string
	e.scalar(&linked, `SELECT subnet_id::text FROM ip_addresses WHERE address = '10.0.1.10'`)
	if linked != parent {
		t.Fatalf("10.0.1.10 linked to %s, want the parent %s", linked, parent)
	}

	// (b) More specific subnet created concurrently: the address is linked
	// to it, not to the parent.
	var child string
	err = race(inv("10.0.2.10/24"), func(tx db.Querier) {
		if err := tx.QueryRow(e.ctx, `INSERT INTO ip_subnets (cidr) VALUES ('10.0.2.0/24') RETURNING id`).Scan(&child); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatalf("inventory: %v", err)
	}
	e.scalar(&linked, `SELECT subnet_id::text FROM ip_addresses WHERE address = '10.0.2.10'`)
	if linked != child {
		t.Fatalf("10.0.2.10 linked to %s, want the most specific subnet %s", linked, child)
	}
}

// TestDiskBytesCountsLocalSpaceOnce is RF-06 end to end: ZFS datasets and
// network mounts do not inflate the asset's disk_bytes.
func TestDiskBytesCountsLocalSpaceOnce(t *testing.T) {
	e := newEnv(t)
	node := e.server("pve1", "agent", nil)
	const gib = uint64(1) << 30
	inv := nodeInventory("pve1")
	inv.Filesystems = []protocol.Filesystem{
		{Mountpoint: "/", Device: "rpool/ROOT/pve-1", FSType: "zfs", Total: 900 * gib, Used: 30 * gib},
		{Mountpoint: "/rpool", Device: "rpool", FSType: "zfs", Total: 870 * gib},
		{Mountpoint: "/rpool/data", Device: "rpool/data", FSType: "zfs", Total: 870 * gib},
		{Mountpoint: "/rpool/data/subvol-101-disk-0", Device: "rpool/data/subvol-101-disk-0", FSType: "zfs", Total: 8 * gib, Used: 2 * gib},
		{Mountpoint: "/mnt/pve/backup", Device: "nas:/backup", FSType: "nfs4", Total: 40000 * gib, Used: 9000 * gib},
	}
	e.apply(node, inv, discovery.ApplyOptions{})
	// rpool: 32 GiB used + 870 GiB available; the NFS mount is not local.
	if got := *e.asset(node).DiskBytes; got != int64(902*gib) {
		t.Fatalf("disk_bytes = %d GiB, want 902", got/int64(gib))
	}
	if n := e.count(`SELECT count(*) FROM asset_filesystems WHERE asset_id = $1`, node); n != 5 {
		t.Fatalf("filesystems = %d: every mount is still listed", n)
	}
}
