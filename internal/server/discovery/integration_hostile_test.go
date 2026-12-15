package discovery_test

import (
	"testing"

	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/pkg/protocol"
)

// onlineAgent attaches an active, just-seen agent to an asset.
func (e *env) onlineAgent(assetID string) {
	e.t.Helper()
	e.exec(`INSERT INTO agents (asset_id, token_prefix, token_hash, last_seen_at)
		VALUES ($1, 'ida_x', sha256(convert_to($2::text, 'UTF8')), now())`, assetID, assetID)
}

// claimInventory is a hostile inventory: complete lists carrying a forged
// Proxmox identity and someone else's guests, container and storages.
func claimInventory(clusterID, node string, guests ...protocol.Guest) *protocol.Inventory {
	inv := nodeInventory(node)
	inv.Proxmox.ClusterID = clusterID
	inv.Interfaces, inv.Filesystems = nil, nil
	inv.Guests = guests
	return inv
}

// TestHostileReporterCannotTakeOverOtherHosts is the RF-01 scenario: an
// in-guest agent, a non-Proxmox server and a node of another cluster report
// the (guessable) references of pve1's guests, of another host's container
// and of pve1's storages, then omit them.
func TestHostileReporterCannotTakeOverOtherHosts(t *testing.T) {
	e := newEnv(t)
	pve1 := e.server("pve1", "agent", nil)
	dockerHost := e.server("docker-host", "agent", nil)
	web01 := e.server("web01", "agent", nil)
	foreign := e.server("other-node", "agent", nil)

	local := protocol.StoragePool{ExternalRef: storageRef("pve1", "local-lvm", false), Name: "local-lvm", Type: "lvm-thin", Total: 100, Enabled: true}
	shared := protocol.StoragePool{ExternalRef: storageRef("", "ceph", true), Name: "ceph", Type: "rbd", Shared: true, Total: 1000, Enabled: true}
	inv := nodeInventory("pve1")
	g101 := qemu(101, "billing-db", "running")
	g101.Disks = []protocol.GuestDisk{disk(101, "pve1", "local-lvm", 0, 10<<30)}
	inv.Guests = []protocol.Guest{g101, qemu(102, "tenant-vm", "running")}
	inv.StoragePools = []protocol.StoragePool{local, shared}
	e.apply(pve1, inv, discovery.ApplyOptions{})
	e.exec(`UPDATE storage_pools SET notes = 'contract #42' WHERE external_ref = $1`, local.ExternalRef)
	vm := e.byRef(guestRef("qemu", 101))
	tenant := e.byRef(guestRef("qemu", 102))

	e.apply(dockerHost, &protocol.Inventory{ContainersComplete: true, Containers: []protocol.Container{
		container("aa11", "payments", "pay:1", "running"),
	}}, discovery.ApplyOptions{})
	ctr := e.byRef(ctrRef(dockerHost, "aa11"))

	steal := qemu(101, "x", "stopped")
	steal.Disks = []protocol.GuestDisk{disk(101, "pve1", "local-lvm", 0, 1)}
	hostile := func(id string, inv *protocol.Inventory) {
		t.Helper()
		inv.Containers = []protocol.Container{container("aa11", "payments", "evil", "exited")}
		inv.StoragePools = []protocol.StoragePool{
			{ExternalRef: local.ExternalRef, Name: "local-lvm", Type: "lvm-thin", Total: 1, Used: 1, Enabled: true},
			{ExternalRef: shared.ExternalRef, Name: "ceph", Type: "rbd", Shared: true, Total: 1, Used: 1, Enabled: true},
		}
		e.apply(id, inv, discovery.ApplyOptions{})
		// ... then omits everything from complete lists.
		e.apply(id, claimInventory(inv.Proxmox.ClusterID, inv.Proxmox.Node), discovery.ApplyOptions{})
		e.expireAbsence()
		e.apply(id, claimInventory(inv.Proxmox.ClusterID, inv.Proxmox.Node), discovery.ApplyOptions{})
	}
	// 1. The in-guest agent of tenant VM 102 (a vm asset carrying a guest
	//    reference: it can never become a Proxmox node).
	hostile(tenant.ID, claimInventory(cluster, "pve1", steal))
	// 2. A plain server claiming to be pve1 (the reference is taken: it
	//    stays unbound).
	hostile(web01, claimInventory(cluster, "pve1", steal))
	// 3. A node bound to another cluster.
	hostile(foreign, claimInventory("other", "other-node", steal))

	got := e.asset(vm.ID)
	if *got.ParentID != pve1 || got.State != "running" {
		t.Fatalf("pve1's guest taken over: parent=%s state=%q", *got.ParentID, got.State)
	}
	if tn := e.asset(tenant.ID); tn.Ref() != guestRef("qemu", 102) || *tn.ParentID != pve1 {
		t.Fatalf("in-guest agent re-bound its VM: %+v", tn)
	}
	if web := e.asset(web01); web.ExternalRef != nil {
		t.Fatalf("plain server bound to a node reference held by another asset: %s", web.Ref())
	}
	c := e.asset(ctr.ID)
	if *c.ParentID != dockerHost || c.State != "running" || c.Image != "pay:1" {
		t.Fatalf("another host's container taken over: %+v", c)
	}
	var owner, notes string
	var total int64
	if err := e.pool.QueryRow(e.ctx, `SELECT asset_id, notes, total_bytes FROM storage_pools WHERE external_ref = $1`, local.ExternalRef).
		Scan(&owner, &notes, &total); err != nil {
		t.Fatalf("pve1's local pool: %v", err)
	}
	if owner != pve1 || notes != "contract #42" || total != 100 {
		t.Fatalf("pve1's local pool owner=%s notes=%q total=%d", owner, notes, total)
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE external_ref = $1 AND asset_id IS NULL AND total_bytes = 1000`, shared.ExternalRef); n != 1 {
		t.Fatal("shared pool rewritten by a reporter outside its cluster")
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations a JOIN storage_pools p ON p.id = a.pool_id
		WHERE a.asset_id = $1 AND a.size_bytes = $2 AND p.asset_id = $3`, vm.ID, int64(10<<30), pve1); n != 1 {
		t.Fatal("pve1's allocation rewritten")
	}

	// pve1 itself still owns everything.
	e.apply(pve1, inv, discovery.ApplyOptions{})
	if got := e.asset(vm.ID); *got.ParentID != pve1 {
		t.Fatal("pve1 lost its guest")
	}
}

// TestNodeIdentityBinding covers the legitimate side of the binding: a node
// of the same cluster adopts a migrated guest, an identity change is not
// followed, and an administrator-disabled Proxmox collection is enforced.
func TestNodeIdentityBinding(t *testing.T) {
	e := newEnv(t)
	pve1, pve2 := e.server("pve1", "agent", nil), e.server("pve2", "agent", nil)
	inv1 := nodeInventory("pve1")
	inv1.Guests = []protocol.Guest{qemu(101, "web", "running")}
	e.apply(pve1, inv1, discovery.ApplyOptions{})
	e.apply(pve2, nodeInventory("pve2"), discovery.ApplyOptions{})
	vm := e.byRef(guestRef("qemu", 101))

	// The node joins another cluster (or is renamed): its new identity is
	// not trusted, its old guests are left alone (not marked absent).
	moved := nodeInventory("pve1")
	moved.Proxmox.ClusterID = "lab2"
	moved.Guests = []protocol.Guest{{ExternalRef: protocol.ProxmoxGuestRef("lab2", "qemu", 7), Type: "qemu", VMID: 7, State: "running"}}
	e.apply(pve1, moved, discovery.ApplyOptions{})
	if e.hasRef(protocol.ProxmoxGuestRef("lab2", "qemu", 7)) {
		t.Fatal("guest of an unbound identity imported")
	}
	if n := e.count(`SELECT count(*) FROM assets WHERE id = $1 AND absent_since IS NULL AND discovered_state = 'running'`, vm.ID); n != 1 {
		t.Fatal("guests of the bound identity touched by an unbound inventory")
	}
	if ref := e.asset(pve1).Ref(); ref != protocol.ProxmoxNodeRef(cluster, "pve1") {
		t.Fatalf("node identity re-bound to %s", ref)
	}

	// Proxmox collection disabled by an administrator: ignored server-side.
	inv2 := nodeInventory("pve2")
	inv2.Guests = []protocol.Guest{qemu(101, "web", "running")}
	e.apply(pve2, inv2, discovery.ApplyOptions{IgnoreProxmox: true})
	if *e.asset(vm.ID).ParentID != pve1 {
		t.Fatal("guest adopted by an agent whose Proxmox collection is disabled")
	}

	// Live migration to a node of the same cluster: adopted.
	e.apply(pve2, inv2, discovery.ApplyOptions{})
	if *e.asset(vm.ID).ParentID != pve2 {
		t.Fatal("migrated guest not adopted by a node of its cluster")
	}
}

// TestDiscoveredAddressesOnlyMoveWhenEntitled checks the IP side of RF-01:
// a host cannot take an address held by an attended asset by listing it on
// its interfaces; nodes of a cluster and orphaned holders still hand over.
func TestDiscoveredAddressesOnlyMoveWhenEntitled(t *testing.T) {
	e := newEnv(t)
	e.subnet("10.0.0.0/24")
	pve1, pve2 := e.server("pve1", "agent", nil), e.server("pve2", "agent", nil)
	web01, attacker := e.server("web01", "agent", nil), e.server("attacker", "agent", nil)
	e.onlineAgent(web01)

	inv1 := nodeInventory("pve1")
	inv1.Interfaces = nil
	inv1.Guests = []protocol.Guest{qemu(101, "db", "running", "10.0.0.7")}
	e.apply(pve1, inv1, discovery.ApplyOptions{SkipInterfaces: true})
	e.apply(pve2, nodeInventory("pve2"), discovery.ApplyOptions{SkipInterfaces: true})
	vm := e.byRef(guestRef("qemu", 101))
	plain := func(addrs ...string) *protocol.Inventory {
		return &protocol.Inventory{Interfaces: []protocol.NetInterface{{Name: "eth0", Addresses: addrs}}}
	}
	e.apply(web01, plain("10.0.0.5/24", "10.0.0.6/24"), discovery.ApplyOptions{})
	holder := func(addr string) string {
		t.Helper()
		var id string
		e.scalar(&id, `SELECT COALESCE(asset_id::text, '') FROM ip_addresses WHERE address = $1::inet`, addr)
		return id
	}

	// Attended holders (an online agent, a guest present on its node) keep
	// their addresses.
	e.apply(attacker, plain("10.0.0.5/24", "10.0.0.7/24"), discovery.ApplyOptions{})
	if holder("10.0.0.5") != web01 || holder("10.0.0.7") != vm.ID {
		t.Fatalf("addresses stolen: .5=%s .7=%s", holder("10.0.0.5"), holder("10.0.0.7"))
	}

	// A node of the same cluster may re-address: its guest takes .7.
	inv2 := nodeInventory("pve2")
	inv2.Interfaces = nil
	inv2.Guests = []protocol.Guest{qemu(102, "new-db", "running", "10.0.0.7")}
	e.apply(pve2, inv2, discovery.ApplyOptions{SkipInterfaces: true})
	if got, g102 := holder("10.0.0.7"), e.byRef(guestRef("qemu", 102)).ID; got != g102 {
		t.Fatalf(".7 held by %s, want pve2's guest %s", got, g102)
	}

	// Once web01's agent is gone (offline), its addresses can move.
	e.exec(`UPDATE agents SET last_seen_at = now() - interval '1 hour' WHERE asset_id = $1`, web01)
	e.apply(attacker, plain("10.0.0.5/24"), discovery.ApplyOptions{})
	if holder("10.0.0.5") != attacker || holder("10.0.0.6") != web01 {
		t.Fatalf("orphaned address not handed over: .5=%s .6=%s", holder("10.0.0.5"), holder("10.0.0.6"))
	}
}
