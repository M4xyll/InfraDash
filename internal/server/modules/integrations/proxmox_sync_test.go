package integrations

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/pkg/protocol"
	"github.com/infradash/infradash/pkg/proxmox"
)

// cannedSnapshot is a 3-node cluster: pve1 offline, pve2 and pve3 online.
func cannedSnapshot(at time.Time, netIn uint64, uptime uint64) *proxmox.Snapshot {
	const cid = "lab"
	node := func(name string, online bool) proxmox.NodeSnapshot {
		n := proxmox.NodeSnapshot{Name: name, Ref: protocol.ProxmoxNodeRef(cid, name), Online: online}
		if online {
			n.CPUs, n.MemoryTotal, n.MemoryUsed, n.Uptime = 16, 64<<30, 20<<30, 3600
		}
		return n
	}
	guest := func(node, typ string, vmid int, template bool) proxmox.NodeGuest {
		return proxmox.NodeGuest{Node: node, Guest: protocol.Guest{
			ExternalRef: protocol.ProxmoxGuestRef(cid, typ, vmid), Type: typ, VMID: vmid, Template: template,
			State: "running", MACAddresses: []string{}, IPAddresses: []string{}, Tags: []string{}, Disks: []protocol.GuestDisk{},
		}}
	}
	pool := func(node, id string, shared bool) proxmox.NodeStorage {
		n := node
		if shared {
			n = ""
		}
		return proxmox.NodeStorage{Node: n, Pool: protocol.StoragePool{
			ExternalRef: protocol.ProxmoxStorageRef(cid, node, id, shared), Name: id, Shared: shared, Enabled: true,
		}}
	}
	counters := func(node string, typ string, vmid int) proxmox.GuestCounters {
		return proxmox.GuestCounters{Ref: protocol.ProxmoxGuestRef(cid, typ, vmid), Node: node, State: "running",
			CPUFraction: 0.25, CPUs: 2, Mem: 1 << 30, MaxMem: 2 << 30, NetIn: netIn, NetOut: netIn / 2, Uptime: uptime}
	}
	return &proxmox.Snapshot{
		ClusterID: cid, ClusterName: "lab", Version: "8.3.2", LocalNode: "pve2",
		Nodes: []proxmox.NodeSnapshot{node("pve1", false), node("pve2", true), node("pve3", true)},
		Guests: []proxmox.NodeGuest{
			guest("pve1", "qemu", 101, false), guest("pve2", "lxc", 102, false),
			guest("pve3", "qemu", 103, false), guest("pve2", "qemu", 9000, true),
		},
		Storage:        []proxmox.NodeStorage{pool("pve2", "local-lvm", false), pool("pve3", "local-lvm", false), pool("pve2", "ceph", true)},
		Live:           []proxmox.GuestCounters{counters("pve1", "qemu", 101), counters("pve2", "lxc", 102), counters("pve3", "qemu", 103)},
		GuestsComplete: true, StorageComplete: false, Warnings: []string{"storage of node pve1 not collected: node is offline"},
		CollectedAt: at,
	}
}

func refsOf[T any](items []T, ref func(T) string) string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, ref(it))
	}
	return strings.Join(out, ",")
}

func TestBuildNodeInventories(t *testing.T) {
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	invs := buildNodeInventories(cannedSnapshot(at, 1000, 100))
	if got := refsOf(invs, func(n nodeInventory) string { return n.Node.Name }); got != "pve2,pve1,pve3" {
		t.Fatalf("order %s (the shared storage holder must come first)", got)
	}
	byNode := map[string]*protocol.Inventory{}
	for _, n := range invs {
		byNode[n.Node.Name] = n.Inv
		inv := n.Inv
		if inv.Hypervisor != "proxmox" || inv.Proxmox == nil || inv.Proxmox.ClusterID != "lab" || inv.Proxmox.Node != n.Node.Name ||
			inv.Proxmox.Version != "8.3.2" {
			t.Fatalf("%s: proxmox info %+v", n.Node.Name, inv.Proxmox)
		}
		if !inv.GuestsComplete || inv.StorageComplete || inv.ContainersComplete {
			t.Fatalf("%s: completeness flags must follow the snapshot", n.Node.Name)
		}
		if inv.Interfaces == nil || inv.Filesystems == nil || inv.Containers == nil || inv.Guests == nil || inv.StoragePools == nil {
			t.Fatalf("%s: nil lists", n.Node.Name)
		}
		if inv.Host.Hostname != n.Node.Name || inv.Host.VirtualizationRole != "host" {
			t.Fatalf("%s: host %+v", n.Node.Name, inv.Host)
		}
	}
	guestRef := func(g protocol.Guest) string { return g.ExternalRef }
	poolRef := func(p protocol.StoragePool) string { return p.ExternalRef }
	if got := refsOf(byNode["pve2"].Guests, guestRef); got != "pve:lab:lxc:102,pve:lab:qemu:9000" {
		t.Fatalf("pve2 guests %s", got)
	}
	if got := refsOf(byNode["pve1"].Guests, guestRef); got != "pve:lab:qemu:101" {
		t.Fatalf("pve1 guests %s", got)
	}
	if got := refsOf(byNode["pve2"].StoragePools, poolRef); got != "pve:lab:storage:pve2:local-lvm,pve:lab:storage:shared:ceph" {
		t.Fatalf("pve2 pools %s", got)
	}
	if got := refsOf(byNode["pve3"].StoragePools, poolRef); got != "pve:lab:storage:pve3:local-lvm" {
		t.Fatalf("pve3 pools %s (shared storages must be attached once)", got)
	}
	if len(byNode["pve1"].StoragePools) != 0 {
		t.Fatal("offline node got storages")
	}
	h := byNode["pve2"].Host
	if h.CPUThreads != 16 || h.MemoryTotal != 64<<30 || h.PlatformVersion != "8.3.2" || !h.BootTime.Equal(at.Add(-time.Hour)) {
		t.Fatalf("pve2 host facts %+v", h)
	}
	if v := byNode["pve3"].Host.PlatformVersion; v != "" {
		t.Fatalf("version of a non-local node is unknown, got %q", v)
	}
	if !byNode["pve1"].Host.BootTime.IsZero() {
		t.Fatal("offline node must have no boot time")
	}
}

// fakeSink records the reconciliation calls.
type fakeSink struct {
	mu       sync.Mutex
	failNode string
	ensured  []string
	applied  map[string]discovery.ApplyOptions
	reports  map[string][]protocol.GuestReport
}

func newFakeSink() *fakeSink {
	return &fakeSink{applied: map[string]discovery.ApplyOptions{}, reports: map[string][]protocol.GuestReport{}}
}

func (f *fakeSink) EnsureProxmoxNode(_ context.Context, nodeRef, nodeName string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if nodeName == f.failNode {
		return "", errors.New("db: connection reset")
	}
	if nodeRef != protocol.ProxmoxNodeRef("lab", nodeName) {
		return "", errors.New("bad ref " + nodeRef)
	}
	f.ensured = append(f.ensured, nodeName)
	return "asset-" + nodeName, nil
}

func (f *fakeSink) ApplyInventory(_ context.Context, assetID string, _ *protocol.Inventory, opts discovery.ApplyOptions) (*discovery.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applied[assetID] = opts
	return &discovery.Result{}, nil
}

func (f *fakeSink) ApplyGuestReports(_ context.Context, assetID string, reports []protocol.GuestReport, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports[assetID] = reports
	return nil
}

func TestApplySnapshot(t *testing.T) {
	sink := newFakeSink()
	env := &proxmoxEnv{
		sink:     sink,
		hasAgent: func(_ context.Context, id string) (bool, error) { return id == "asset-pve3", nil },
		rates:    newRateTrackers(), log: discardLog(),
	}
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	st, err := env.apply(context.Background(), "integ-1", cannedSnapshot(at, 1000, 100))
	if err != nil {
		t.Fatal(err)
	}
	if st.nodes != 3 || st.guests != 4 || st.storages != 3 || st.warnings != 1 {
		t.Fatalf("stats %+v", st)
	}
	if !strings.Contains(st.message(), "3 node(s), 4 guest(s), 3 storage(s) with 1 warning(s)") {
		t.Fatalf("message %q", st.message())
	}
	if got := strings.Join(sink.ensured, ","); got != "pve2,pve1,pve3" {
		t.Fatalf("nodes ensured %s", got)
	}
	for asset, wantSkipHost := range map[string]bool{"asset-pve1": true, "asset-pve2": false, "asset-pve3": true} {
		o := sink.applied[asset]
		if o.Reporter != discovery.SourceProxmox || !o.SkipInterfaces || !o.SkipFilesystems || o.SkipHostFacts != wantSkipHost {
			t.Fatalf("%s options %+v", asset, o)
		}
	}
	for asset, ref := range map[string]string{"asset-pve1": "pve:lab:qemu:101", "asset-pve2": "pve:lab:lxc:102", "asset-pve3": "pve:lab:qemu:103"} {
		rs := sink.reports[asset]
		if len(rs) != 1 || rs[0].ExternalRef != ref || rs[0].NetRxBps != 0 || rs[0].CPUPercent != 25 {
			t.Fatalf("%s reports %+v", asset, rs)
		}
	}

	// The next sync of the same integration yields rates from the deltas.
	if _, err := env.apply(context.Background(), "integ-1", cannedSnapshot(at.Add(10*time.Second), 1000+12500, 110)); err != nil {
		t.Fatal(err)
	}
	if rx := sink.reports["asset-pve2"][0].NetRxBps; rx != 10000 {
		t.Fatalf("rx rate %d bps, want 10000 (12500 bytes in 10 s)", rx)
	}
	// Another integration has its own tracker.
	if env.rates.get("integ-2") == env.rates.get("integ-1") {
		t.Fatal("trackers shared between integrations")
	}
	env.rates.retain([]string{"integ-2"})
	if len(env.rates.m) != 1 {
		t.Fatal("retain did not prune")
	}

	// A failing node does not stop the others, and the error names it
	// without leaking the internal cause.
	sink2 := newFakeSink()
	sink2.failNode = "pve3"
	env.sink = sink2
	_, err = env.apply(context.Background(), "integ-1", cannedSnapshot(at.Add(20*time.Second), 30000, 120))
	if err == nil {
		t.Fatal("expected an error")
	}
	if msg := publicMessage(err, redactor{}); !strings.Contains(msg, "pve3") || strings.Contains(msg, "connection reset") {
		t.Fatalf("message %q", msg)
	}
	if len(sink2.applied) != 2 || sink2.reports["asset-pve3"] != nil || sink2.reports["asset-pve2"] == nil {
		t.Fatalf("other nodes must still be applied: %v %v", sink2.applied, sink2.reports)
	}
}

func TestGroupReportsByNode(t *testing.T) {
	live := []proxmox.GuestCounters{{Ref: "a", Node: "n1"}, {Ref: "b", Node: "n2"}, {Ref: "c", Node: "n1"}, {Ref: "d"}}
	reports := []protocol.GuestReport{{ExternalRef: "a"}, {ExternalRef: "b"}, {ExternalRef: "c"}, {ExternalRef: "d"}, {ExternalRef: "x"}}
	got := groupReportsByNode(live, reports)
	if len(got) != 2 || got[0].node != "n1" || len(got[0].reports) != 2 || got[1].node != "n2" || len(got[1].reports) != 1 {
		t.Fatalf("groups %+v", got)
	}
}
