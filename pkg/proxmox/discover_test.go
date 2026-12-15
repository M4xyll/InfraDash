package proxmox

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

func discoverFull(t *testing.T, f *fakePVE, opts DiscoverOptions) *Snapshot {
	t.Helper()
	snap, err := Discover(context.Background(), f.client(t), opts)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	return snap
}

func guestByVMID(t *testing.T, snap *Snapshot, vmid int) NodeGuest {
	t.Helper()
	for _, g := range snap.Guests {
		if g.Guest.VMID == vmid {
			return g
		}
	}
	t.Fatalf("guest %d not found", vmid)
	return NodeGuest{}
}

func TestDiscoverClusterWithDetails(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	before := time.Now().UTC()
	snap := discoverFull(t, f, DiscoverOptions{WithDetails: true, WithGuestIPs: true})

	if snap.ClusterID != "homelab" || snap.ClusterName != "homelab" || snap.Version != "8.3.2" || snap.LocalNode != "pve1" {
		t.Errorf("identity = %q %q %q %q", snap.ClusterID, snap.ClusterName, snap.Version, snap.LocalNode)
	}
	if snap.CollectedAt.Before(before) || snap.CollectedAt.Location() != time.UTC {
		t.Errorf("CollectedAt = %v", snap.CollectedAt)
	}
	if !snap.GuestsComplete || snap.StorageComplete {
		t.Errorf("complete flags = guests %v storage %v (pve3 is offline)", snap.GuestsComplete, snap.StorageComplete)
	}

	wantNodes := []NodeSnapshot{
		{Name: "pve1", Ref: "pve:homelab:node:pve1", Online: true, CPUs: 32, MemoryTotal: 134850355200, MemoryUsed: 53687091200, Uptime: 1209600},
		{Name: "pve2", Ref: "pve:homelab:node:pve2", Online: true, CPUs: 16, MemoryTotal: 67276111872, MemoryUsed: 21474836480, Uptime: 864000},
		{Name: "pve3", Ref: "pve:homelab:node:pve3"},
	}
	if !reflect.DeepEqual(snap.Nodes, wantNodes) {
		t.Errorf("Nodes = %+v", snap.Nodes)
	}

	var vmids []int
	for _, g := range snap.Guests {
		vmids = append(vmids, g.Guest.VMID)
	}
	if !reflect.DeepEqual(vmids, []int{100, 101, 102, 200, 201, 9000}) {
		t.Fatalf("guest order = %v", vmids)
	}

	web := guestByVMID(t, snap, 100)
	wantWeb := protocol.Guest{
		ExternalRef: "pve:homelab:qemu:100", Type: "qemu", VMID: 100, Name: "web-01", State: "running",
		CPUs: 4, MemoryMax: 8589934592, DiskMax: 32<<30 + 100<<30 + 4<<20, OSType: "l26",
		MACAddresses: []string{"bc:24:11:3a:5f:01", "bc:24:11:3a:5f:02"},
		IPAddresses:  []string{"10.0.10.21", "2001:db8:10::21", "192.168.20.21", "172.17.0.1"},
		Tags:         []string{"prod", "web"},
		NICs: []protocol.GuestNIC{
			{Name: "net0", MAC: "bc:24:11:3a:5f:01", Bridge: "vmbr0"},
			{Name: "net1", MAC: "bc:24:11:3a:5f:02", Bridge: "vmbr1"},
		},
		Disks: []protocol.GuestDisk{
			{ExternalRef: "pve:homelab:disk:local-lvm:vm-100-disk-0", StorageRef: "pve:homelab:storage:pve1:local-lvm", Name: "scsi0", Volume: "local-lvm:vm-100-disk-0", SizeBytes: 32 << 30},
			{ExternalRef: "pve:homelab:disk:ceph-pool:vm-100-disk-1", StorageRef: "pve:homelab:storage:shared:ceph-pool", Name: "scsi1", Volume: "ceph-pool:vm-100-disk-1", SizeBytes: 100 << 30},
			{ExternalRef: "pve:homelab:disk:local-lvm:vm-100-disk-2", StorageRef: "pve:homelab:storage:pve1:local-lvm", Name: "efidisk0", Volume: "local-lvm:vm-100-disk-2", SizeBytes: 4 << 20},
		},
	}
	if web.Node != "pve1" || !reflect.DeepEqual(web.Guest, wantWeb) {
		t.Errorf("web-01 =\n%+v\nwant\n%+v", web.Guest, wantWeb)
	}

	// Guest agent not running: guest kept without IPs; pass-through disk counted
	// in DiskMax but not reported as a pool allocation.
	win := guestByVMID(t, snap, 101).Guest
	if len(win.IPAddresses) != 0 || win.IPAddresses == nil || len(win.Disks) != 3 || win.OSType != "win11" {
		t.Errorf("win-srv = %+v", win)
	}
	if want := uint64(80<<30 + 3907018584<<10 + 4<<20 + 4<<20); win.DiskMax != want {
		t.Errorf("win-srv DiskMax = %d, want %d", win.DiskMax, want)
	}

	// Config failure: kept with the /cluster/resources details.
	db := guestByVMID(t, snap, 102)
	if db.Node != "pve2" || db.Guest.Name != "db-01" || db.Guest.CPUs != 8 || db.Guest.MemoryMax != 17179869184 ||
		db.Guest.DiskMax != 107374182400 || len(db.Guest.Disks) != 0 || len(db.Guest.MACAddresses) != 0 {
		t.Errorf("db-01 = %+v", db)
	}

	ct := guestByVMID(t, snap, 200).Guest
	wantCTDisks := []protocol.GuestDisk{
		{ExternalRef: "pve:homelab:disk:local-lvm:vm-200-disk-0", StorageRef: "pve:homelab:storage:pve1:local-lvm", Name: "rootfs", Volume: "local-lvm:vm-200-disk-0", SizeBytes: 8 << 30},
		{ExternalRef: "pve:homelab:disk:ceph-pool:vm-200-disk-1", StorageRef: "pve:homelab:storage:shared:ceph-pool", Name: "mp0", Volume: "ceph-pool:vm-200-disk-1", SizeBytes: 2 << 30},
	}
	if ct.Type != "lxc" || ct.ExternalRef != "pve:homelab:lxc:200" || !reflect.DeepEqual(ct.Disks, wantCTDisks) ||
		!reflect.DeepEqual(ct.IPAddresses, []string{"10.0.10.53", "2001:db8:10::53"}) ||
		!reflect.DeepEqual(ct.MACAddresses, []string{"bc:24:11:7e:2a:10"}) || ct.DiskMax != 10<<30 {
		t.Errorf("dns = %+v", ct)
	}

	offline := guestByVMID(t, snap, 201)
	if offline.Node != "pve3" || offline.Guest.State != "unknown" || offline.Guest.Name != "proxy" {
		t.Errorf("proxy = %+v", offline)
	}
	if f.hitCount("/nodes/pve3/lxc/201/config") != 0 || f.hitCount("/nodes/pve3/storage") != 0 {
		t.Error("offline node must not be queried")
	}

	tpl := guestByVMID(t, snap, 9000).Guest
	if !tpl.Template || len(tpl.Disks) != 1 || tpl.Disks[0].StorageRef != "pve:homelab:storage:pve1:local-lvm" {
		t.Errorf("template = %+v", tpl)
	}
	if f.hitCount("/nodes/pve1/qemu/9000/agent/network-get-interfaces") != 0 {
		t.Error("templates must not be asked for IPs")
	}

	joined := strings.Join(snap.Warnings, "\n")
	for _, want := range []string{"pve:homelab:qemu:102", "pve3", "IP addresses of 1 guest(s)", "QEMU guest agent is not running"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings %q should mention %q", joined, want)
		}
	}
	if strings.Contains(joined, testSecret) {
		t.Fatal("warnings leak the secret")
	}
}

func TestDiscoverStorageSharedDedup(t *testing.T) {
	snap := discoverFull(t, newFakePVE(t, clusteredRoutes()), DiscoverOptions{})
	var refs []string
	byRef := map[string]NodeStorage{}
	for _, s := range snap.Storage {
		refs = append(refs, s.Pool.ExternalRef)
		byRef[s.Pool.ExternalRef] = s
	}
	wantRefs := []string{
		"pve:homelab:storage:pve1:local",
		"pve:homelab:storage:pve1:local-lvm",
		"pve:homelab:storage:pve1:old-dir",
		"pve:homelab:storage:pve2:local",
		"pve:homelab:storage:pve2:local-lvm",
		"pve:homelab:storage:shared:ceph-pool",
		"pve:homelab:storage:shared:nfs-backup",
	}
	if !reflect.DeepEqual(refs, wantRefs) {
		t.Fatalf("storage refs = %v", refs)
	}
	ceph := byRef["pve:homelab:storage:shared:ceph-pool"]
	if ceph.Node != "" || !ceph.Pool.Shared || ceph.Pool.Type != "ceph" || ceph.Pool.Total != 3298534883328 {
		t.Errorf("ceph = %+v", ceph)
	}
	// Inactive on pve1, active on pve2: the active numbers win.
	nfs := byRef["pve:homelab:storage:shared:nfs-backup"]
	if nfs.Node != "" || nfs.Pool.Total != 8796093022208 || nfs.Pool.Used != 2199023255552 || !nfs.Pool.Enabled || nfs.Pool.Type != "nfs" {
		t.Errorf("nfs = %+v", nfs)
	}
	lvm := byRef["pve:homelab:storage:pve2:local-lvm"]
	if lvm.Node != "pve2" || lvm.Pool.Type != "lvm-thin" || lvm.Pool.Name != "local-lvm" ||
		!reflect.DeepEqual(lvm.Pool.Content, []string{"rootdir", "images"}) {
		t.Errorf("pve2 local-lvm = %+v", lvm)
	}
	if old := byRef["pve:homelab:storage:pve1:old-dir"]; old.Pool.Enabled {
		t.Errorf("old-dir = %+v", old)
	}
}

func TestDiscoverLocalOnly(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	snap := discoverFull(t, f, DiscoverOptions{LocalOnly: true, Node: "pve2", WithDetails: true})
	if len(snap.Nodes) != 1 || snap.Nodes[0].Name != "pve1" {
		t.Fatalf("Nodes = %+v", snap.Nodes)
	}
	for _, g := range snap.Guests {
		if g.Node != "pve1" {
			t.Errorf("guest %d on %s leaked into a pve1-only discovery", g.Guest.VMID, g.Node)
		}
	}
	if len(snap.Guests) != 4 || !snap.StorageComplete || !snap.GuestsComplete {
		t.Errorf("guests=%d storageComplete=%v", len(snap.Guests), snap.StorageComplete)
	}
	for _, s := range snap.Storage {
		if s.Node != "pve1" && s.Node != "" {
			t.Errorf("storage of %s leaked", s.Node)
		}
	}
	if f.hitCount("/nodes/pve2/storage") != 0 || f.hitCount("/nodes/pve2/qemu/102/config") != 0 {
		t.Error("pve2 must not be queried")
	}
	if len(snap.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", snap.Warnings)
	}
}

func TestDiscoverNodeFilter(t *testing.T) {
	snap := discoverFull(t, newFakePVE(t, clusteredRoutes()), DiscoverOptions{Node: "pve2"})
	if len(snap.Guests) != 1 || snap.Guests[0].Guest.VMID != 102 || len(snap.Live) != 1 {
		t.Fatalf("guests = %+v", snap.Guests)
	}
	if snap.StorageComplete {
		t.Error("StorageComplete must be false without details")
	}
	// pve2 storage lists fine, but the config of guest 102 fails: its disks are
	// unknown, so storage must not be reconciled.
	snap = discoverFull(t, newFakePVE(t, clusteredRoutes()), DiscoverOptions{Node: "pve2", WithDetails: true})
	if snap.StorageComplete || len(snap.Storage) == 0 {
		t.Errorf("StorageComplete = %v with %d pools, want false with pools", snap.StorageComplete, len(snap.Storage))
	}
	_, err := Discover(context.Background(), newFakePVE(t, clusteredRoutes()).client(t), DiscoverOptions{Node: "nope"})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("unknown node error = %v", err)
	}
	_, err = Discover(context.Background(), newFakePVE(t, clusteredRoutes()).client(t), DiscoverOptions{Node: "../x"})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("invalid node error = %v", err)
	}
}

func TestDiscoverWithoutDetails(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	snap := discoverFull(t, f, DiscoverOptions{})
	web := guestByVMID(t, snap, 100).Guest
	if web.DiskMax != 34359738368 || len(web.Disks) != 0 || len(web.MACAddresses) != 0 || web.OSType != "" || web.CPUs != 4 {
		t.Errorf("web-01 = %+v", web)
	}
	if f.hitCount("/nodes/pve1/qemu/100/config") != 0 || f.hitCount("/nodes/pve1/qemu/100/agent/network-get-interfaces") != 0 {
		t.Error("no per-guest call expected without details/IPs")
	}
	// Lists must serialize as [] (the protocol never sends null lists).
	for _, g := range snap.Guests {
		b, err := json.Marshal(g.Guest)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "null") {
			t.Errorf("guest %d serializes a null: %s", g.Guest.VMID, b)
		}
	}
}

func TestDiscoverLiveCounters(t *testing.T) {
	snap := discoverFull(t, newFakePVE(t, clusteredRoutes()), DiscoverOptions{})
	var refs []string
	for _, l := range snap.Live {
		refs = append(refs, l.Ref)
	}
	want := []string{"pve:homelab:qemu:100", "pve:homelab:qemu:101", "pve:homelab:qemu:102", "pve:homelab:lxc:200", "pve:homelab:lxc:201"}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("live refs = %v (templates excluded)", refs)
	}
	web := snap.Live[0]
	wantWeb := GuestCounters{
		Ref: "pve:homelab:qemu:100", Node: "pve1", State: "running", CPUFraction: 0.0523, CPUs: 4,
		Mem: 4294967296, MaxMem: 8589934592, NetIn: 1073741824, NetOut: 2147483648,
		DiskRead: 5368709120, DiskWrite: 10737418240, Uptime: 86400,
	}
	if web != wantWeb {
		t.Errorf("live web-01 = %+v", web)
	}
}

func TestDiscoverStandalone(t *testing.T) {
	snap := discoverFull(t, newFakePVE(t, standaloneRoutes()), DiscoverOptions{WithDetails: true, WithGuestIPs: true})
	if snap.ClusterID != "standalone-pve" || snap.ClusterName != "" || snap.LocalNode != "pve" {
		t.Fatalf("identity = %q %q %q", snap.ClusterID, snap.ClusterName, snap.LocalNode)
	}
	if len(snap.Nodes) != 1 || snap.Nodes[0].Ref != "pve:standalone-pve:node:pve" {
		t.Errorf("Nodes = %+v", snap.Nodes)
	}
	g := snap.Guests[0].Guest
	if g.ExternalRef != "pve:standalone-pve:qemu:100" || len(g.Disks) != 1 ||
		g.Disks[0].ExternalRef != "pve:standalone-pve:disk:local-zfs:vm-100-disk-0" ||
		g.Disks[0].StorageRef != "pve:standalone-pve:storage:pve:local-zfs" ||
		!reflect.DeepEqual(g.MACAddresses, []string{"bc:24:11:ab:cd:ef"}) {
		t.Errorf("guest = %+v", g)
	}
	if !snap.StorageComplete || len(snap.Storage) != 2 || snap.Storage[1].Pool.Type != "zfs" || snap.Storage[1].Node != "pve" {
		t.Errorf("storage = %+v", snap.Storage)
	}
}

func TestDiscoverListingFailuresReturnErrors(t *testing.T) {
	for _, broken := range []string{"/version", "/cluster/status", "/nodes", "/cluster/resources?type=vm"} {
		routes := clusteredRoutes()
		routes[broken] = route{status: 403, reason: "Permission check failed", body: `{"data":null}`}
		_, err := Discover(context.Background(), newFakePVE(t, routes).client(t), DiscoverOptions{})
		if err == nil || !IsAuthError(err) {
			t.Errorf("%s broken: error = %v, want 403", broken, err)
		}
	}
}

func TestDiscoverRefusesEmptyNodeList(t *testing.T) {
	routes := clusteredRoutes()
	routes["/nodes"] = route{body: `{"data":[]}`}
	_, err := Discover(context.Background(), newFakePVE(t, routes).client(t), DiscoverOptions{})
	if err == nil || !strings.Contains(err.Error(), "no node visible") {
		t.Fatalf("error = %v", err)
	}
}

func TestDiscoverStorageFailureIsPartial(t *testing.T) {
	routes := clusteredRoutes()
	routes["/nodes/pve2/storage"] = route{status: 500, reason: "storage status timeout"}
	snap := discoverFull(t, newFakePVE(t, routes), DiscoverOptions{WithDetails: true})
	if snap.StorageComplete {
		t.Error("StorageComplete must be false when a node's storage fails")
	}
	for _, s := range snap.Storage {
		if s.Node == "pve2" {
			t.Errorf("unexpected pve2 storage %+v", s)
		}
	}
}

func TestDiscoverCancelledContext(t *testing.T) {
	c := newFakePVE(t, clusteredRoutes()).client(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Discover(ctx, c, DiscoverOptions{WithDetails: true}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if _, err := Discover(context.Background(), nil, DiscoverOptions{}); err == nil {
		t.Fatal("nil client must be rejected")
	}
}

func TestDiscoverPerGuestTimeout(t *testing.T) {
	routes := clusteredRoutes()
	routes["/nodes/pve1/qemu/100/agent/network-get-interfaces"] = route{hang: true}
	f := newFakePVE(t, routes)
	start := time.Now()
	snap := discoverFull(t, f, DiscoverOptions{WithDetails: true, WithGuestIPs: true, PerGuestTimeout: 200 * time.Millisecond})
	if time.Since(start) > 5*time.Second {
		t.Fatal("per-guest timeout not applied")
	}
	if web := guestByVMID(t, snap, 100).Guest; len(web.IPAddresses) != 0 || len(web.Disks) != 3 {
		t.Errorf("web-01 should keep its config but have no IPs: %+v", web)
	}
	if !strings.Contains(strings.Join(snap.Warnings, " "), "IP addresses of 2 guest(s)") {
		t.Errorf("warnings = %v", snap.Warnings)
	}
}

func TestDiscoverOptionsDefaults(t *testing.T) {
	o := DiscoverOptions{}.withDefaults()
	if o.PerGuestTimeout != DefaultPerGuestTimeout || o.Concurrency != DefaultConcurrency {
		t.Errorf("defaults = %+v", o)
	}
	if o := (DiscoverOptions{Concurrency: 1000}).withDefaults(); o.Concurrency != maxConcurrency {
		t.Errorf("concurrency not capped: %d", o.Concurrency)
	}
}
