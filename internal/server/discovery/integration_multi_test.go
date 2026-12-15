package discovery_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/pkg/protocol"
)

func TestApplyInventoryGuestMigration(t *testing.T) {
	e := newEnv(t)
	a, b := e.server("pve1", "agent", nil), e.server("pve2", "agent", nil)

	invA := nodeInventory("pve1")
	g := qemu(101, "web", "running")
	g.Disks = []protocol.GuestDisk{disk(101, "pve1", "local-lvm", 0, 10<<30)}
	invA.Guests = []protocol.Guest{g}
	invA.StoragePools = []protocol.StoragePool{{ExternalRef: storageRef("pve1", "local-lvm", false), Name: "local-lvm", Type: "lvm-thin", Total: 100}}
	e.apply(a, invA, discovery.ApplyOptions{})
	vm := e.byRef(guestRef("qemu", 101))
	e.drain()

	// Live migration with local disk: pve2 now reports the guest.
	invB := nodeInventory("pve2")
	gb := qemu(101, "web", "running")
	gb.Disks = []protocol.GuestDisk{disk(101, "pve2", "local-lvm", 0, 10<<30)}
	invB.Guests = []protocol.Guest{gb}
	invB.StoragePools = []protocol.StoragePool{{ExternalRef: storageRef("pve2", "local-lvm", false), Name: "local-lvm", Type: "lvm-thin", Total: 100}}
	res := e.apply(b, invB, discovery.ApplyOptions{})
	if len(res.Created) != 0 || len(res.Updated) != 2 { // the guest + pve2's host facts
		t.Fatalf("migration result = %+v", res)
	}
	moved := e.byRef(guestRef("qemu", 101))
	if moved.ID != vm.ID || *moved.ParentID != b {
		t.Fatalf("guest not moved: %+v", moved)
	}
	var poolNode string
	e.scalar(&poolNode, `SELECT p.asset_id FROM storage_allocations s JOIN storage_pools p ON p.id = s.pool_id WHERE s.asset_id = $1`, vm.ID)
	if poolNode != b {
		t.Fatal("allocation did not follow the guest to the new node's pool")
	}

	// pve1 no longer lists it: it is not "missing" since it lives under pve2.
	invA.Guests = []protocol.Guest{}
	e.apply(a, invA, discovery.ApplyOptions{})
	if got := e.asset(vm.ID); got.State != "running" || *got.ParentID != b {
		t.Fatalf("guest touched by its previous node: %+v", got)
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations WHERE asset_id = $1`, vm.ID); n != 1 {
		t.Fatalf("previous node removed the migrated guest's allocation: %d", n)
	}
}

func TestApplyInventorySharedStorageAndConcurrentReporters(t *testing.T) {
	e := newEnv(t)
	a, b := e.server("pve1", "agent", nil), e.server("pve2", "agent", nil)
	shared := protocol.StoragePool{ExternalRef: storageRef("", "ceph", true), Name: "ceph", Type: "rbd", Shared: true, Total: 10 << 40, Used: 1 << 40, Enabled: true}

	build := func(node string, n int) *protocol.Inventory {
		inv := nodeInventory(node)
		inv.StoragePools = []protocol.StoragePool{shared}
		// Both nodes claim the same guests: the worst case of a migration
		// storm. Neither may fail, and each ref must exist once.
		for i := range n {
			gg := qemu(500+i, "vm", "running")
			vol := fmt.Sprintf("ceph:vm-%d-disk-0", 500+i)
			gg.Disks = []protocol.GuestDisk{{ExternalRef: protocol.ProxmoxDiskRef(cluster, vol),
				StorageRef: shared.ExternalRef, Volume: vol, SizeBytes: 1 << 30}}
			inv.Guests = append(inv.Guests, gg)
		}
		return inv
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 4 {
		for _, n := range []struct{ id, name string }{{a, "pve1"}, {b, "pve2"}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				// Same complete list each time: a shorter one would rightly mark
				// the extra guests missing and drop their disks.
				if _, err := e.rec.ApplyInventory(e.ctx, n.id, build(n.name, 43), discovery.ApplyOptions{Reporter: discovery.SourceAgent}); err != nil {
					errs <- err
				}
			}()
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent apply: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE external_ref = $1 AND asset_id IS NULL AND type = 'ceph'`, shared.ExternalRef); n != 1 {
		t.Fatalf("shared pool rows = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM assets WHERE kind = 'vm'`); n != 43 {
		t.Fatalf("guest rows = %d, want 43 (one per ref)", n)
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations`); n != 43 {
		t.Fatalf("allocations on the shared pool = %d, want 43", n)
	}
	created := assetIDs(e.drain()[events.AssetCreated])
	if len(created) != 43 {
		t.Fatalf("asset.created events = %d, want 43", len(created))
	}

	// A node that stops listing a shared storage never deletes it.
	inv := nodeInventory("pve1")
	e.apply(a, inv, discovery.ApplyOptions{})
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE external_ref = $1`, shared.ExternalRef); n != 1 {
		t.Fatal("shared pool deleted")
	}
}

func TestApplyInventorySkipOptions(t *testing.T) {
	e := newEnv(t)
	e.subnet("192.0.2.0/24")
	node := e.server("pve1", "agent", nil)
	e.apply(node, fullInventory(), discovery.ApplyOptions{})
	before := e.asset(node)
	e.drain()

	// Agentless integration: only guests/storage are observable.
	inv := fullInventory()
	inv.Host = protocol.HostInfo{Hostname: "from-api", MemoryTotal: 1}
	inv.Interfaces, inv.Filesystems = nil, nil
	inv.Containers, inv.ContainersComplete = nil, false
	inv.Guests[0].State = "paused"
	res := e.apply(node, inv, discovery.ApplyOptions{Reporter: discovery.SourceProxmox,
		SkipHostFacts: true, SkipInterfaces: true, SkipFilesystems: true, SkipIPs: true})
	if len(res.Updated) != 1 {
		t.Fatalf("result = %+v", res)
	}
	after := e.asset(node)
	if after.Hostname != before.Hostname || *after.MemoryBytes != *before.MemoryBytes {
		t.Fatal("host facts written despite SkipHostFacts")
	}
	if e.count(`SELECT count(*) FROM asset_interfaces WHERE asset_id = $1`, node) != 3 ||
		e.count(`SELECT count(*) FROM asset_filesystems WHERE asset_id = $1`, node) != 2 ||
		e.count(`SELECT count(*) FROM ip_addresses`) != 3 {
		t.Fatal("skipped sections were reconciled")
	}
	if st := e.byRef(guestRef("qemu", 101)).State; st != "paused" {
		t.Fatalf("guest state = %q", st)
	}

	// SkipInterfaces alone: host IPs untouched, guest IPs still reconciled.
	inv = fullInventory()
	inv.Interfaces = nil
	inv.Guests[1].IPAddresses = []string{"192.0.2.150"}
	e.apply(node, inv, discovery.ApplyOptions{SkipInterfaces: true})
	if e.count(`SELECT count(*) FROM ip_addresses WHERE address = '192.0.2.10' AND asset_id = $1`, node) != 1 {
		t.Fatal("host IP reconciled although interfaces were skipped")
	}
	dns := e.byRef(guestRef("lxc", 102))
	if e.count(`SELECT count(*) FROM ip_addresses WHERE asset_id = $1 AND address = '192.0.2.150'`, dns.ID) != 1 ||
		e.count(`SELECT count(*) FROM ip_addresses WHERE address = '192.0.2.102'`) != 0 {
		t.Fatal("guest IPs not reconciled")
	}
}

func TestApplyInventoryIPRules(t *testing.T) {
	e := newEnv(t)
	wide, narrow := e.subnet("10.0.0.0/8"), e.subnet("10.1.0.0/16")
	v6 := e.subnet("2001:db8::/64")
	node := e.server("n1", "agent", nil)
	other := e.server("n2", "agent", nil)
	e.exec(`INSERT INTO ip_addresses (address, status, source, description) VALUES ('10.1.2.4', 'reserved', 'manual', 'gateway VIP')`)
	e.exec(`INSERT INTO ip_addresses (address, status, asset_id, source, is_primary) VALUES ('10.2.0.9', 'assigned', $1, 'agent', true)`, other)
	e.exec(`INSERT INTO ip_addresses (address, status, asset_id, source) VALUES ('10.2.0.10', 'assigned', $1, 'agent')`, other)
	e.exec(`INSERT INTO ip_addresses (address, status, asset_id, source) VALUES ('10.1.2.5', 'assigned', $1, 'agent')`, node)
	e.exec(`INSERT INTO ip_addresses (address, status, asset_id, source, is_primary) VALUES ('10.3.0.1', 'assigned', $1, 'agent', true)`, node)

	inv := nodeInventory("n1")
	inv.Hypervisor, inv.Proxmox = "", nil
	inv.Interfaces = []protocol.NetInterface{
		{Name: "eth0", MAC: "AA:AA:AA:AA:AA:01", Addresses: []string{"10.1.2.3/16", "10.1.2.4/16", "2001:db8::5/64", "fe80::2/64"}},
		{Name: "eth1", Addresses: []string{"10.2.0.9/24", "198.51.100.7/24"}},
	}
	e.apply(node, inv, discovery.ApplyOptions{})

	var subnet string
	e.scalar(&subnet, `SELECT subnet_id FROM ip_addresses WHERE address = '10.1.2.3'`)
	if subnet != narrow {
		t.Fatalf("10.1.2.3 in %s, want most specific %s (not %s)", subnet, narrow, wide)
	}
	e.scalar(&subnet, `SELECT subnet_id FROM ip_addresses WHERE address = '2001:db8::5'`)
	if subnet != v6 {
		t.Fatal("IPv6 address not recorded in its subnet")
	}
	if e.count(`SELECT count(*) FROM ip_addresses WHERE address = '10.1.2.4' AND source = 'manual' AND status = 'reserved' AND asset_id IS NULL AND description = 'gateway VIP'`) != 1 {
		t.Fatal("manual row modified")
	}
	if e.count(`SELECT count(*) FROM ip_addresses WHERE address = '198.51.100.7'`) != 0 {
		t.Fatal("address outside known subnets recorded")
	}
	if e.count(`SELECT count(*) FROM ip_addresses WHERE address = '10.1.2.5'`) != 0 ||
		e.count(`SELECT count(*) FROM ip_addresses WHERE address = '10.3.0.1'`) != 0 {
		t.Fatal("stale agent addresses of the asset not deleted")
	}
	// An address moved from another asset: re-linked, primary flag dropped.
	if e.count(`SELECT count(*) FROM ip_addresses WHERE address = '10.2.0.9' AND asset_id = $1 AND NOT is_primary AND interface_name = 'eth1'`, node) != 1 {
		t.Fatal("moved address not re-linked")
	}
	if e.count(`SELECT count(*) FROM ip_addresses WHERE address = '10.2.0.10' AND asset_id = $1`, other) != 1 {
		t.Fatal("another asset's address deleted")
	}
	if e.count(`SELECT count(*) FROM ip_addresses WHERE address = '10.1.2.3' AND mac = 'aa:aa:aa:aa:aa:01' AND status = 'assigned' AND source = 'agent'`) != 1 {
		t.Fatal("address row fields")
	}

	// SkipIPs leaves everything in place even when interfaces change.
	inv.Interfaces = nil
	e.apply(node, inv, discovery.ApplyOptions{SkipIPs: true})
	if e.count(`SELECT count(*) FROM ip_addresses WHERE asset_id = $1`, node) != 3 {
		t.Fatal("SkipIPs did not skip")
	}
}

func TestApplyInventoryBackupTargetCapacity(t *testing.T) {
	e := newEnv(t)
	node := e.server("nas", "agent", nil)
	other := e.server("other", "agent", nil)
	var agentTarget, manualTarget, unmatched, foreign string
	e.scalar(&agentTarget, `INSERT INTO backup_targets (name, type, asset_id, capacity_source, mountpoint)
		VALUES ('nas backup', 'server', $1, 'agent', '/mnt/backup/') RETURNING id`, node)
	e.scalar(&manualTarget, `INSERT INTO backup_targets (name, type, asset_id, capacity_source, mountpoint, total_bytes, used_bytes)
		VALUES ('manual', 'server', $1, 'manual', '/mnt/backup', 5, 1) RETURNING id`, node)
	e.scalar(&unmatched, `INSERT INTO backup_targets (name, type, asset_id, capacity_source, mountpoint, total_bytes)
		VALUES ('gone', 'server', $1, 'agent', '/srv/none', 7) RETURNING id`, node)
	e.scalar(&foreign, `INSERT INTO backup_targets (name, type, asset_id, capacity_source, mountpoint)
		VALUES ('foreign', 'server', $1, 'agent', '/mnt/backup') RETURNING id`, other)

	inv := nodeInventory("nas")
	e.apply(node, inv, discovery.ApplyOptions{})

	check := func(id string, total, used int64, measured bool) {
		t.Helper()
		var gotTotal, gotUsed int64
		var hasTS bool
		if err := e.pool.QueryRow(e.ctx, `SELECT total_bytes, used_bytes, capacity_updated_at IS NOT NULL FROM backup_targets WHERE id = $1`, id).
			Scan(&gotTotal, &gotUsed, &hasTS); err != nil {
			t.Fatal(err)
		}
		if gotTotal != total || gotUsed != used || hasTS != measured {
			t.Errorf("target %s = %d/%d measured=%v, want %d/%d measured=%v", id, gotTotal, gotUsed, hasTS, total, used, measured)
		}
	}
	check(agentTarget, 4<<40, 1<<40, true)
	check(manualTarget, 5, 1, false)
	check(unmatched, 7, 0, false)
	check(foreign, 0, 0, false)

	// Filesystems skipped: capacity is not refreshed.
	inv.Filesystems[1].Used = 2 << 40
	e.apply(node, inv, discovery.ApplyOptions{SkipFilesystems: true})
	check(agentTarget, 4<<40, 1<<40, true)
}

func TestApplyInventoryAgentAndIntegrationShareNode(t *testing.T) {
	e := newEnv(t)
	node, err := e.rec.EnsureProxmoxNode(e.ctx, protocol.ProxmoxNodeRef(cluster, "pve1"), "pve1")
	if err != nil {
		t.Fatal(err)
	}
	// The agent on the node reports everything (pve storages + its zfs pool).
	e.apply(node, fullInventory(), discovery.ApplyOptions{Reporter: discovery.SourceAgent})
	pools := e.count(`SELECT count(*) FROM storage_pools`)
	allocs := e.count(`SELECT count(*) FROM storage_allocations`)

	// The integration syncs the same node: it sees Proxmox storages only and
	// no Docker, even if it (wrongly) claims a complete empty container list.
	sync := fullInventory()
	sync.StoragePools = sync.StoragePools[:2] // no zfs:tank
	sync.Containers, sync.ContainersComplete = nil, true
	e.apply(node, sync, discovery.ApplyOptions{Reporter: discovery.SourceProxmox,
		SkipHostFacts: true, SkipInterfaces: true, SkipFilesystems: true, SkipIPs: true})
	if e.count(`SELECT count(*) FROM storage_pools`) != pools {
		t.Fatal("integration deleted the agent's zfs pool")
	}
	if e.count(`SELECT count(*) FROM assets WHERE kind = 'container'`) != 2 {
		t.Fatal("integration deleted the agent's containers")
	}

	// The agent restarts with its Proxmox collector disabled: no Proxmox
	// identity, an empty guest list and only its zfs pool.
	agent := nodeInventory("pve1")
	agent.Hypervisor, agent.Proxmox = "", nil
	agent.Containers = fullInventory().Containers
	agent.StoragePools = fullInventory().StoragePools[2:]
	e.apply(node, agent, discovery.ApplyOptions{Reporter: discovery.SourceAgent})
	if n := e.count(`SELECT count(*) FROM assets WHERE kind = 'vm' AND discovered_state = 'missing'`); n != 0 {
		t.Fatalf("%d integration guests marked missing by an agent that cannot see them", n)
	}
	if e.count(`SELECT count(*) FROM storage_pools`) != pools || e.count(`SELECT count(*) FROM storage_allocations`) != allocs {
		t.Fatal("agent without Proxmox data deleted Proxmox storage rows")
	}

	// The integration remains authoritative for guests.
	sync.Guests = sync.Guests[:1]
	e.apply(node, sync, discovery.ApplyOptions{Reporter: discovery.SourceProxmox,
		SkipHostFacts: true, SkipInterfaces: true, SkipFilesystems: true, SkipIPs: true})
	e.expireAbsence()
	e.apply(node, sync, discovery.ApplyOptions{Reporter: discovery.SourceProxmox,
		SkipHostFacts: true, SkipInterfaces: true, SkipFilesystems: true, SkipIPs: true})
	if st := e.byRef(guestRef("lxc", 102)).State; st != "missing" {
		t.Fatalf("guest absent from the integration sync: state %q", st)
	}
}
