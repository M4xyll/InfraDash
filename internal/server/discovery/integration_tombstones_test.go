package discovery_test

import (
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/discovery"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// Deleting a container, a guest or a storage pool from the inventory UI
// records a tombstone (deleted_discovered_assets): later inventories
// reporting the same external_ref must not re-create it, while siblings and
// the rest of the report keep being reconciled.
func TestApplyInventorySkipsDeletedAssets(t *testing.T) {
	e := newEnv(t)
	node := e.server("pve1", "agent", nil)
	e.subnet("192.0.2.0/24")

	if res := e.apply(node, fullInventory(), discovery.ApplyOptions{}); len(res.Created) != 4 {
		t.Fatalf("first apply = %+v", res)
	}

	ctr := ctrRef(node, "aaaaaaaaaaaa1111")
	guest := guestRef("qemu", 101)
	pool := protocol.NamespacedRef(node, protocol.ZFSPoolRef("tank"))

	// The user deletes them from the UI: the rows are gone and a tombstone
	// keeps their reference.
	e.exec(`INSERT INTO deleted_discovered_assets (external_ref, kind, name) VALUES ($1, 'container', 'nginx')`, ctr)
	e.exec(`INSERT INTO deleted_discovered_assets (external_ref, kind, name) VALUES ($1, 'vm', 'web')`, guest)
	e.exec(`INSERT INTO deleted_discovered_assets (external_ref, kind, name) VALUES ($1, 'storage_pool', 'tank')`, pool)
	e.exec(`DELETE FROM assets WHERE external_ref IN ($1, $2)`, ctr, guest)
	e.exec(`DELETE FROM storage_pools WHERE external_ref = $1`, pool)

	e.apply(node, fullInventory(), discovery.ApplyOptions{})

	if e.hasRef(ctr) {
		t.Fatal("deleted container re-created")
	}
	if e.hasRef(guest) {
		t.Fatal("deleted guest re-created")
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE external_ref = $1`, pool); n != 0 {
		t.Fatalf("deleted pool re-created (%d rows)", n)
	}
	// Siblings are still reconciled.
	if !e.hasRef(ctrRef(node, "bbbbbbbbbbbb2222")) {
		t.Fatal("sibling container dropped")
	}
	if !e.hasRef(guestRef("lxc", 102)) {
		t.Fatal("sibling guest dropped")
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE external_ref = $1`, storageRef("pve1", "local-lvm", false)); n != 1 {
		t.Fatal("sibling pool dropped")
	}
	// The tombstones survived the re-application.
	if n := e.count(`SELECT count(*) FROM deleted_discovered_assets`); n != 3 {
		t.Fatalf("tombstones = %d, want 3", n)
	}
}

// Container references are namespaced with the host's asset id: a tombstone
// on one host must not hide the same Docker container reported by another.
func TestTombstoneIsNamespacedPerHost(t *testing.T) {
	e := newEnv(t)
	h1 := e.server("host1", "agent", nil)
	h2 := e.server("host2", "agent", nil)
	inv := func() *protocol.Inventory {
		return &protocol.Inventory{
			Containers:         []protocol.Container{container("aaaaaaaaaaaa1111", "nginx", "nginx:1.27", "running")},
			ContainersComplete: true,
		}
	}
	if res := e.apply(h1, inv(), discovery.ApplyOptions{}); len(res.Created) != 1 {
		t.Fatalf("first apply = %+v", res)
	}

	ctr1 := ctrRef(h1, "aaaaaaaaaaaa1111")
	e.exec(`INSERT INTO deleted_discovered_assets (external_ref, kind, name) VALUES ($1, 'container', 'nginx')`, ctr1)
	e.exec(`DELETE FROM assets WHERE external_ref = $1`, ctr1)

	if res := e.apply(h1, inv(), discovery.ApplyOptions{}); len(res.Created) != 0 {
		t.Fatalf("tombstoned container re-created: %+v", res)
	}
	if res := e.apply(h2, inv(), discovery.ApplyOptions{}); len(res.Created) != 1 {
		t.Fatalf("other host's container not created: %+v", res)
	}
	if !e.hasRef(ctrRef(h2, "aaaaaaaaaaaa1111")) {
		t.Fatal("container of host2 missing")
	}
}
