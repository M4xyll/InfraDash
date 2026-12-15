package discovery_test

import (
	"errors"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/pkg/protocol"
)

// fullInventory is the reference node inventory used by several tests: two
// guests (+ a template), two containers, three pools, one guest disk.
func fullInventory() *protocol.Inventory {
	inv := nodeInventory("pve1")
	g101 := qemu(101, "web", "running", "192.0.2.101", "10.99.0.1")
	g101.Disks = []protocol.GuestDisk{disk(101, "pve1", "local-lvm", 0, 32<<30), disk(101, "pve1", "local-lvm", 1, 8<<30)}
	tpl := qemu(9000, "template", "stopped")
	tpl.Template = true
	tpl.Disks = []protocol.GuestDisk{disk(9000, "pve1", "local-lvm", 0, 2<<30)}
	inv.Guests = []protocol.Guest{g101, lxc(102, "dns", "running", "192.0.2.102"), tpl}
	inv.Containers = []protocol.Container{
		container("aaaaaaaaaaaa1111", "nginx", "nginx:1.27", "running"),
		container("bbbbbbbbbbbb2222", "redis", "redis:7", "running"),
	}
	inv.StoragePools = []protocol.StoragePool{
		{ExternalRef: storageRef("pve1", "local-lvm", false), Name: "local-lvm", Type: "lvm-thin", Total: 1 << 40, Used: 1 << 38, Enabled: true, Content: []string{"images", "rootdir"}},
		{ExternalRef: storageRef("pve1", "nas", true), Name: "nas", Type: "nfs", Total: 8 << 40, Used: 2 << 40, Shared: true, Enabled: true, Content: []string{"backup"}},
		{ExternalRef: protocol.ZFSPoolRef("tank"), Name: "tank", Type: "zfs", Total: 2 << 40, Used: 1 << 40, Enabled: true},
	}
	return inv
}

func TestApplyInventoryFirstReportCreatesEverything(t *testing.T) {
	e := newEnv(t)
	loc := e.location("DC1")
	node := e.server("pve1", "agent", &loc)
	subnet := e.subnet("192.0.2.0/24")

	res := e.apply(node, fullInventory(), discovery.ApplyOptions{})
	if len(res.Created) != 4 || len(res.Updated) != 1 || len(res.Deleted) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if res.Updated[0].AssetID != node || res.Updated[0].Kind != "server" {
		t.Fatalf("reporting asset not reported as updated: %+v", res.Updated)
	}
	evs := e.drain()
	if len(evs[events.AssetCreated]) != 4 || len(evs[events.AssetUpdated]) != 1 || len(evs[events.AssetDeleted]) != 0 {
		t.Fatalf("events = %v", evs)
	}

	// Host facts.
	h := e.asset(node)
	if h.Hostname != "pve1" || h.OS != "debian 12.5" || h.CPUModel != "AMD EPYC" || *h.CPUCores != 16 ||
		*h.MemoryBytes != 64<<30 || *h.DiskBytes != (100<<30)+(4<<40) || h.Hypervisor != "proxmox" ||
		h.ExternalRef == nil || *h.ExternalRef != protocol.ProxmoxNodeRef(cluster, "pve1") {
		t.Fatalf("host facts = %+v", h)
	}

	// Guests: kind vm, subtype by type, under the node, in its location; template skipped.
	g := e.byRef(guestRef("qemu", 101))
	if g.Kind != "vm" || g.Subtype != "vm" || g.Source != "proxmox" || *g.ParentID != node || *g.LocationID != loc ||
		g.Name != "web" || g.OS != "Linux" || *g.CPUCores != 2 || *g.MemoryBytes != 2<<30 || *g.DiskBytes != 32<<30 ||
		g.State != "running" {
		t.Fatalf("qemu guest = %+v", g)
	}
	if c := e.byRef(guestRef("lxc", 102)); c.Subtype != "lxc" || c.OS != "Debian" {
		t.Fatalf("lxc guest = %+v", c)
	}
	if e.hasRef(guestRef("qemu", 9000)) {
		t.Fatal("template imported")
	}

	// Containers.
	c := e.byRef(ctrRef(node, "aaaaaaaaaaaa1111"))
	if c.Kind != "container" || c.Subtype != "docker" || c.Source != "agent" || *c.ParentID != node ||
		c.Name != "nginx" || c.Image != "nginx:1.27" || c.State != "running" {
		t.Fatalf("container = %+v", c)
	}

	// Interfaces and filesystems mirror the report.
	if n := e.count(`SELECT count(*) FROM asset_interfaces WHERE asset_id = $1`, node); n != 3 {
		t.Fatalf("interfaces = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM asset_filesystems WHERE asset_id = $1`, node); n != 2 {
		t.Fatalf("filesystems = %d", n)
	}

	// Storage: local pool owned by the node, shared pool ownerless, zfs namespaced.
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE asset_id = $1 AND external_ref = $2 AND type = 'lvm-thin' AND source = 'proxmox'`,
		node, storageRef("pve1", "local-lvm", false)); n != 1 {
		t.Fatal("local pool missing")
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE asset_id IS NULL AND shared AND external_ref = $1`, storageRef("pve1", "nas", true)); n != 1 {
		t.Fatal("shared pool must be ownerless")
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE asset_id = $1 AND source = 'agent' AND external_ref = $2`,
		node, protocol.NamespacedRef(node, "zfs:tank")); n != 1 {
		t.Fatal("zfs pool not namespaced")
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations a JOIN storage_pools p ON p.id = a.pool_id
		WHERE a.asset_id = $1 AND p.name = 'local-lvm' AND a.source = 'proxmox' AND a.name IN ('vm-101-disk-0', 'vm-101-disk-1')`, g.ID); n != 2 {
		t.Fatalf("allocations = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations`); n != 2 {
		t.Fatalf("template disk allocated: %d allocations", n)
	}

	// IPs: only inside known subnets, never loopback/link-local/docker bridge.
	if n := e.count(`SELECT count(*) FROM ip_addresses WHERE address = '192.0.2.10' AND asset_id = $1 AND interface_name = 'vmbr0'
		AND mac = 'aa:bb:cc:dd:ee:01' AND subnet_id = $2 AND status = 'assigned' AND source = 'agent'`, node, subnet); n != 1 {
		t.Fatal("host address not recorded")
	}
	if n := e.count(`SELECT count(*) FROM ip_addresses WHERE address = '192.0.2.101' AND asset_id = $1 AND mac = 'bc:24:11:00:00:65'`, g.ID); n != 1 {
		t.Fatal("guest address not recorded")
	}
	if n := e.count(`SELECT count(*) FROM ip_addresses`); n != 3 {
		t.Fatalf("ip rows = %d, want 3 (host + 2 guests)", n)
	}

	// Re-applying the same inventory changes nothing and publishes nothing.
	res = e.apply(node, fullInventory(), discovery.ApplyOptions{})
	if len(res.Created)+len(res.Updated)+len(res.Deleted) != 0 {
		t.Fatalf("idempotent re-apply reported changes: %+v", res)
	}
	if evs := e.drain(); len(evs) != 0 {
		t.Fatalf("idempotent re-apply published %v", evs)
	}
}

func TestApplyInventoryUpdatesAndRemovals(t *testing.T) {
	e := newEnv(t)
	node := e.server("pve1", "agent", nil)
	e.subnet("192.0.2.0/24")
	e.apply(node, fullInventory(), discovery.ApplyOptions{})
	e.drain()

	nginx := e.byRef(ctrRef(node, "aaaaaaaaaaaa1111"))
	e.deps.Live.Set(events.LiveMetrics{AssetID: nginx.ID, TS: time.Now()})
	g101 := e.byRef(guestRef("qemu", 101))
	g102 := e.byRef(guestRef("lxc", 102))

	inv := fullInventory()
	inv.Interfaces[0].Addresses = []string{"192.0.2.11/24"}
	web := inv.Guests[0]
	web.State, web.MemoryMax, web.Name = "stopped", 4<<30, "renamed-in-pve"
	web.IPAddresses = nil // guest agent unavailable: keep its addresses
	web.Disks = web.Disks[:1]
	inv.Guests = []protocol.Guest{web} // lxc 102 vanished
	inv.Containers = []protocol.Container{container("bbbbbbbbbbbb2222", "redis", "redis:7.4", "running")}
	inv.StoragePools = inv.StoragePools[:1] // shared nas and zfs tank vanished

	res := e.apply(node, inv, discovery.ApplyOptions{})
	if len(res.Created) != 0 || len(res.Deleted) != 1 || res.Deleted[0].AssetID != nginx.ID || res.Deleted[0].Kind != "container" {
		t.Fatalf("result = %+v", res)
	}
	evs := e.drain()
	updated := assetIDs(evs[events.AssetUpdated])
	redis := e.byRef(ctrRef(node, "bbbbbbbbbbbb2222"))
	for _, id := range []string{g101.ID, redis.ID} {
		if !updated[id] {
			t.Errorf("no asset.updated for %s (got %v)", id, updated)
		}
	}
	if updated[g102.ID] {
		t.Error("absent guest updated within its grace period")
	}
	if updated[node] {
		t.Error("host facts unchanged but node reported updated")
	}
	if !assetIDs(evs[events.AssetDeleted])[nginx.ID] {
		t.Error("no asset.deleted for the vanished container")
	}
	if _, ok := e.deps.Live.Get(nginx.ID); ok {
		t.Error("live metrics of deleted container kept")
	}

	g := e.asset(g101.ID)
	if g.State != "stopped" || *g.MemoryBytes != 4<<30 || g.Name != "web" {
		t.Fatalf("guest update: %+v (name must stay, runtime fields must change)", g)
	}
	if st := e.asset(g102.ID).State; st != "running" {
		t.Fatalf("absent guest state = %q within its grace period, want running", st)
	}
	if e.hasRef(ctrRef(node, "aaaaaaaaaaaa1111")) {
		t.Fatal("absent container not deleted")
	}
	if img := e.asset(redis.ID).Image; img != "redis:7.4" {
		t.Fatalf("container image = %q", img)
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE external_ref = $1`, protocol.NamespacedRef(node, "zfs:tank")); n != 0 {
		t.Fatal("absent local pool not deleted")
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE external_ref = $1`, storageRef("pve1", "nas", true)); n != 1 {
		t.Fatal("shared pool must never be auto-deleted")
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations WHERE asset_id = $1`, g101.ID); n != 1 {
		t.Fatalf("allocations after disk removal = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM ip_addresses WHERE asset_id = $1`, node); n != 1 {
		t.Fatal("host addresses not reconciled")
	}
	if n := e.count(`SELECT count(*) FROM ip_addresses WHERE address = '192.0.2.11' AND asset_id = $1`, node); n != 1 {
		t.Fatal("new host address missing")
	}
	if n := e.count(`SELECT count(*) FROM ip_addresses WHERE address = '192.0.2.101' AND asset_id = $1`, g101.ID); n != 1 {
		t.Fatal("guest without reported IPs lost its addresses")
	}

	// After the grace period, the next complete list marks it missing
	// (never deleted).
	e.expireAbsence()
	res = e.apply(node, inv, discovery.ApplyOptions{})
	if len(res.Updated) != 1 || res.Updated[0].AssetID != g102.ID || len(res.Deleted) != 0 {
		t.Fatalf("result after the grace period = %+v", res)
	}
	if st := e.asset(g102.ID).State; st != "missing" {
		t.Fatalf("absent guest state = %q, want missing (never deleted)", st)
	}

	// The missing guest comes back: its grace period ends too.
	inv.Guests = append(inv.Guests, lxc(102, "dns", "running"))
	e.apply(node, inv, discovery.ApplyOptions{})
	if st := e.asset(g102.ID).State; st != "running" {
		t.Fatalf("returning guest state = %q", st)
	}
	if n := e.count(`SELECT count(*) FROM assets WHERE absent_since IS NOT NULL`); n != 0 {
		t.Fatalf("%d guests still in an absence grace period", n)
	}
}

func TestApplyInventoryIncompleteListsAreNotReconciled(t *testing.T) {
	e := newEnv(t)
	node := e.server("pve1", "agent", nil)
	e.apply(node, fullInventory(), discovery.ApplyOptions{})
	e.drain()
	guests := e.count(`SELECT count(*) FROM assets WHERE kind = 'vm'`)
	containers := e.count(`SELECT count(*) FROM assets WHERE kind = 'container'`)
	pools := e.count(`SELECT count(*) FROM storage_pools`)
	allocs := e.count(`SELECT count(*) FROM storage_allocations`)

	inv := nodeInventory("pve1")
	inv.GuestsComplete, inv.ContainersComplete, inv.StorageComplete = false, false, false
	res := e.apply(node, inv, discovery.ApplyOptions{})
	if len(res.Created)+len(res.Updated)+len(res.Deleted) != 0 {
		t.Fatalf("incomplete lists changed the inventory: %+v", res)
	}
	if e.count(`SELECT count(*) FROM assets WHERE kind = 'vm' AND discovered_state = 'missing'`) != 0 ||
		e.count(`SELECT count(*) FROM assets WHERE kind = 'vm'`) != guests ||
		e.count(`SELECT count(*) FROM assets WHERE kind = 'container'`) != containers ||
		e.count(`SELECT count(*) FROM storage_pools`) != pools ||
		e.count(`SELECT count(*) FROM storage_allocations`) != allocs {
		t.Fatal("incomplete lists were reconciled")
	}

	// A partial guest list with storage complete only reconciles the disks of
	// the guests it contains.
	inv = fullInventory()
	inv.Guests = inv.Guests[1:2] // lxc 102 only, no disks
	inv.GuestsComplete = false
	e.apply(node, inv, discovery.ApplyOptions{})
	if n := e.count(`SELECT count(*) FROM storage_allocations`); n != allocs {
		t.Fatalf("allocations of unreported guests removed: %d -> %d", allocs, n)
	}
}

func TestApplyInventoryPreservesManualFields(t *testing.T) {
	e := newEnv(t)
	userLoc, otherLoc := e.location("user choice"), e.location("node location")
	node := e.server("pve1", "manual", &otherLoc)
	e.exec(`UPDATE assets SET hostname = 'custom.example', cpu_model = 'typed by user', memory_bytes = 1 WHERE id = $1`, node)
	// A manual VM that carries a guest reference, and a discovered guest the
	// user annotated.
	var manualVM string
	e.scalar(&manualVM, `INSERT INTO assets (kind, parent_id, name, source, external_ref, cpu_cores, description)
		VALUES ('vm', $1, 'My VM', 'manual', $2, 8, 'keep me') RETURNING id`, node, guestRef("qemu", 101))

	inv := fullInventory()
	e.apply(node, inv, discovery.ApplyOptions{})
	h := e.asset(node)
	if h.Hostname != "custom.example" || h.CPUModel != "typed by user" || *h.MemoryBytes != 1 {
		t.Fatalf("manual host fields overwritten: %+v", h)
	}
	if h.OS != "debian 12.5" || *h.CPUCores != 16 || h.DiskBytes == nil {
		t.Fatalf("empty manual host fields not filled: %+v", h)
	}
	vm := e.asset(manualVM)
	if vm.Name != "My VM" || *vm.CPUCores != 8 || *vm.MemoryBytes != 2<<30 || vm.Description != "keep me" ||
		vm.Source != "manual" || vm.State != "running" {
		t.Fatalf("manual vm: %+v", vm)
	}

	dns := e.byRef(guestRef("lxc", 102))
	e.exec(`UPDATE assets SET name = 'dns-renamed', description = 'notes', tags = '{infra}', location_id = $2,
		maintenance = true, attributes = '{"owner":"me"}' WHERE id = $1`, dns.ID, userLoc)
	inv.Guests[1].State = "stopped"
	e.apply(node, inv, discovery.ApplyOptions{})
	got := e.asset(dns.ID)
	var maint bool
	var owner string
	e.scalar(&maint, `SELECT maintenance FROM assets WHERE id = $1`, dns.ID)
	e.scalar(&owner, `SELECT attributes->>'owner' FROM assets WHERE id = $1`, dns.ID)
	if got.Name != "dns-renamed" || got.Description != "notes" || len(got.Tags) != 1 || *got.LocationID != userLoc ||
		!maint || owner != "me" || got.State != "stopped" {
		t.Fatalf("user fields of discovered guest not preserved: %+v", got)
	}
}

func TestApplyInventoryErrors(t *testing.T) {
	e := newEnv(t)
	inv := nodeInventory("x")
	if _, err := e.rec.ApplyInventory(e.ctx, "11111111-1111-4111-8111-111111111111", inv, discovery.ApplyOptions{}); !errors.Is(err, discovery.ErrAssetNotFound) {
		t.Fatalf("unknown asset: %v", err)
	}
	if _, err := e.rec.ApplyInventory(e.ctx, "not-a-uuid", inv, discovery.ApplyOptions{}); !errors.Is(err, discovery.ErrInvalidArgument) {
		t.Fatalf("bad id: %v", err)
	}
	node := e.server("n", "agent", nil)
	if _, err := e.rec.ApplyInventory(e.ctx, node, nil, discovery.ApplyOptions{}); !errors.Is(err, discovery.ErrInvalidArgument) {
		t.Fatalf("nil inventory: %v", err)
	}
}

func TestApplyInventoryHostileInput(t *testing.T) {
	e := newEnv(t)
	node := e.server("n", "agent", nil)
	inv := nodeInventory("n")
	inv.Host.Hostname = "bad\x00name\xff"
	inv.Host.MemoryTotal = ^uint64(0)
	inv.Filesystems = append(inv.Filesystems, protocol.Filesystem{Mountpoint: "/huge", Total: ^uint64(0), Used: ^uint64(0)})
	g := qemu(5, "x\x00y", "running")
	g.MemoryMax = ^uint64(0)
	inv.Guests = []protocol.Guest{g, {ExternalRef: "docker:evil", Type: "qemu"}}
	inv.Containers = []protocol.Container{container("cccc", "", "", "running"), {ExternalRef: guestRef("qemu", 5)}}
	inv.StoragePools = []protocol.StoragePool{{ExternalRef: "pve:lab:storage:n:gluster", Type: "glusterfs", Name: "g"}}
	e.apply(node, inv, discovery.ApplyOptions{})
	if n := e.byRef(guestRef("qemu", 5)).Name; n != "xy" {
		t.Fatalf("guest name = %q", n)
	}
	if e.hasRef("docker:evil") || e.hasRef(ctrRef(node, "evil")) {
		t.Fatal("guest with a docker reference accepted")
	}
	if n := e.count(`SELECT count(*) FROM storage_pools WHERE type = 'other'`); n != 1 {
		t.Fatal("unknown pool type not mapped to other")
	}
	if n := e.byRef(ctrRef(node, "cccc")).Name; n != "cccc" {
		t.Fatalf("unnamed container name = %q", n)
	}
}
