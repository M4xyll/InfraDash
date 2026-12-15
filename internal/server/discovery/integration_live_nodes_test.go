package discovery_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/pkg/protocol"
)

func TestApplyGuestReports(t *testing.T) {
	e := newEnv(t)
	node, other := e.server("pve1", "agent", nil), e.server("pve2", "agent", nil)
	inv := nodeInventory("pve1")
	inv.Guests = []protocol.Guest{qemu(101, "web", "running")}
	inv.Containers = []protocol.Container{container("dddd", "app", "app:1", "running")}
	e.apply(node, inv, discovery.ApplyOptions{})
	invB := nodeInventory("pve2")
	invB.Guests = []protocol.Guest{qemu(201, "elsewhere", "running")}
	e.apply(other, invB, discovery.ApplyOptions{})
	vm, ctr, foreign := e.byRef(guestRef("qemu", 101)), e.byRef(ctrRef(node, "dddd")), e.byRef(guestRef("qemu", 201))
	e.drain()

	// Recent (the live cache drops samples older than its TTL), non-UTC, with
	// sub-second precision that must be truncated.
	at := time.Now().Truncate(time.Second).Add(-time.Minute + 890*time.Millisecond).In(time.FixedZone("CET", 3600))
	reports := []protocol.GuestReport{
		{ExternalRef: guestRef("qemu", 101), State: "running", CPUPercent: 12.5, MemoryUsed: 1 << 30, MemoryTotal: 2 << 30,
			NetRxBps: 8_000_000, NetTxBps: 1_000_000, DiskReadBps: 5, UptimeSeconds: 3600},
		{ExternalRef: "docker:dddd", State: "exited", CPUPercent: 250}, // multi-core container: stored as-is
		{ExternalRef: guestRef("qemu", 201), State: "stopped"},         // another node's guest: ignored
		{ExternalRef: "docker:unknown", State: "running"},              // unknown: ignored
	}
	if err := e.rec.ApplyGuestReports(e.ctx, node, reports, at); err != nil {
		t.Fatal(err)
	}
	wantTS := at.UTC().Truncate(time.Second)
	var ts time.Time
	var cpu float64
	var rx, uptime int64
	if err := e.pool.QueryRow(e.ctx, `SELECT ts, cpu_pct, net_rx_bps, uptime_s FROM metric_samples WHERE asset_id = $1`, vm.ID).
		Scan(&ts, &cpu, &rx, &uptime); err != nil {
		t.Fatal(err)
	}
	if !ts.Equal(wantTS) || ts.Nanosecond() != 0 || cpu != 12.5 || rx != 8_000_000 || uptime != 3600 {
		t.Fatalf("sample = %v %v %v %v", ts, cpu, rx, uptime)
	}
	e.scalar(&cpu, `SELECT cpu_pct FROM metric_samples WHERE asset_id = $1`, ctr.ID)
	if cpu != 250 {
		t.Fatalf("container cpu = %v", cpu)
	}
	if n := e.count(`SELECT count(*) FROM metric_samples WHERE asset_id = $1`, foreign.ID); n != 0 {
		t.Fatal("metrics written for another node's guest")
	}
	if st := e.asset(foreign.ID).State; st != "running" {
		t.Fatal("state of another node's guest changed")
	}

	live, ok := e.deps.Live.Get(vm.ID)
	if !ok || *live.CPUPct != 12.5 || *live.MemUsed != 1<<30 || *live.MemTotal != 2<<30 || *live.NetTxBps != 1_000_000 || !live.TS.Equal(wantTS) {
		t.Fatalf("live cache = %+v (ok=%v)", live, ok)
	}
	evs := e.drain()
	if len(evs[events.MetricsLive]) != 2 {
		t.Fatalf("metrics.live events = %d", len(evs[events.MetricsLive]))
	}
	if upd := assetIDs(evs[events.AssetUpdated]); len(upd) != 1 || !upd[ctr.ID] {
		t.Fatalf("asset.updated = %v, want only the container (state running -> exited)", upd)
	}
	if st := e.asset(ctr.ID).State; st != "exited" {
		t.Fatalf("container state = %q", st)
	}

	// Same second again: ON CONFLICT DO NOTHING, no state event.
	if err := e.rec.ApplyGuestReports(e.ctx, node, reports, at.Add(50*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM metric_samples WHERE asset_id = $1`, vm.ID); n != 1 {
		t.Fatalf("samples = %d", n)
	}
	if upd := e.drain()[events.AssetUpdated]; len(upd) != 0 {
		t.Fatalf("unchanged state published %d updates", len(upd))
	}

	if err := e.rec.ApplyGuestReports(e.ctx, "nope", reports, at); !errors.Is(err, discovery.ErrInvalidArgument) {
		t.Fatalf("bad id: %v", err)
	}
	if err := e.rec.ApplyGuestReports(e.ctx, node, nil, at); err != nil {
		t.Fatalf("empty reports: %v", err)
	}
}

func TestEnsureProxmoxNode(t *testing.T) {
	e := newEnv(t)
	ref := protocol.ProxmoxNodeRef(cluster, "pve1")

	// No match: a new server is created.
	id, err := e.rec.EnsureProxmoxNode(e.ctx, ref, "pve1")
	if err != nil {
		t.Fatal(err)
	}
	a := e.asset(id)
	if a.Kind != "server" || a.Source != "proxmox" || a.Hypervisor != "proxmox" || *a.ExternalRef != ref || a.Name != "pve1" {
		t.Fatalf("created node = %+v", a)
	}
	if c := assetIDs(e.drain()[events.AssetCreated]); !c[id] {
		t.Fatal("no asset.created")
	}
	// By reference: same asset, nothing published.
	again, err := e.rec.EnsureProxmoxNode(e.ctx, ref, "renamed")
	if err != nil || again != id {
		t.Fatalf("by ref: %s %v", again, err)
	}
	if evs := e.drain(); len(evs) != 0 {
		t.Fatalf("idempotent call published %v", evs)
	}

	// Unique server with that hostname (case-insensitive): linked.
	manual := e.server("Rack 4 box", "manual", nil)
	e.exec(`UPDATE assets SET hostname = 'PVE2' WHERE id = $1`, manual)
	ref2 := protocol.ProxmoxNodeRef(cluster, "pve2")
	got, err := e.rec.EnsureProxmoxNode(e.ctx, ref2, "pve2")
	if err != nil || got != manual {
		t.Fatalf("hostname match: %s %v", got, err)
	}
	m := e.asset(manual)
	if *m.ExternalRef != ref2 || m.Hypervisor != "proxmox" || m.Source != "manual" || m.Name != "Rack 4 box" {
		t.Fatalf("linked server = %+v", m)
	}
	if u := assetIDs(e.drain()[events.AssetUpdated]); !u[manual] {
		t.Fatal("no asset.updated for the linked server")
	}

	// Ambiguous name (two servers): a new one is created instead of guessing.
	e.server("pve3", "manual", nil)
	e.server("PVE3", "agent", nil)
	got, err = e.rec.EnsureProxmoxNode(e.ctx, protocol.ProxmoxNodeRef(cluster, "pve3"), "pve3")
	if err != nil {
		t.Fatal(err)
	}
	if e.asset(got).Source != "proxmox" || e.count(`SELECT count(*) FROM assets WHERE lower(name) = 'pve3'`) != 3 {
		t.Fatal("ambiguous match not resolved by creation")
	}

	// A server linked to another reference is not a candidate.
	linked := e.server("pve4", "manual", nil)
	e.exec(`UPDATE assets SET external_ref = 'pve:othercluster:node:pve4' WHERE id = $1`, linked)
	got, err = e.rec.EnsureProxmoxNode(e.ctx, protocol.ProxmoxNodeRef(cluster, "pve4"), "pve4")
	if err != nil || got == linked {
		t.Fatalf("linked server reused: %s %v", got, err)
	}

	// Empty name falls back to the node part of the reference.
	got, err = e.rec.EnsureProxmoxNode(e.ctx, protocol.ProxmoxNodeRef(cluster, "pve5"), " ")
	if err != nil || e.asset(got).Name != "pve5" {
		t.Fatalf("name fallback: %v", err)
	}

	for _, bad := range []string{"", "docker:x", "pve:lab:qemu:1", "pve:lab:node:"} {
		if _, err := e.rec.EnsureProxmoxNode(e.ctx, bad, "x"); !errors.Is(err, discovery.ErrInvalidArgument) {
			t.Errorf("ref %q: %v", bad, err)
		}
	}
}

func TestEnsureProxmoxNodeConcurrent(t *testing.T) {
	e := newEnv(t)
	e.server("pve9", "manual", nil) // name candidate raced against creation
	ref := protocol.ProxmoxNodeRef(cluster, "pve9")
	var wg sync.WaitGroup
	ids := make([]string, 8)
	errs := make([]error, 8)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids[i], errs[i] = e.rec.EnsureProxmoxNode(e.ctx, ref, "pve9")
		}()
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil || ids[i] != ids[0] {
			t.Fatalf("call %d: %s %v (first %s)", i, ids[i], errs[i], ids[0])
		}
	}
	if n := e.count(`SELECT count(*) FROM assets WHERE external_ref = $1`, ref); n != 1 {
		t.Fatalf("assets with the node ref = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM assets WHERE kind = 'server'`); n != 1 {
		t.Fatalf("servers = %d, want the matched one only", n)
	}
}

func TestApplyInventoryLinksNodeCreatedByIntegration(t *testing.T) {
	e := newEnv(t)
	// The integration created the node asset; the agent's own asset reports
	// the same node: the reference stays with the first holder, no error.
	nodeAsset, err := e.rec.EnsureProxmoxNode(e.ctx, protocol.ProxmoxNodeRef(cluster, "pve1"), "pve1")
	if err != nil {
		t.Fatal(err)
	}
	agentAsset := e.server("pve1-agent", "agent", nil)
	e.apply(agentAsset, nodeInventory("pve1"), discovery.ApplyOptions{})
	if got := e.asset(agentAsset); got.ExternalRef != nil || got.Hypervisor != "proxmox" {
		t.Fatalf("agent asset = %+v", got)
	}
	if got := e.asset(nodeAsset); *got.ExternalRef != protocol.ProxmoxNodeRef(cluster, "pve1") {
		t.Fatal("node ref moved")
	}
}

func TestGuestWithOwnAgent(t *testing.T) {
	e := newEnv(t)
	node := e.server("pve1", "agent", nil)
	inv := nodeInventory("pve1")
	inv.Guests = []protocol.Guest{qemu(101, "web", "running")}
	e.apply(node, inv, discovery.ApplyOptions{})
	vm := e.byRef(guestRef("qemu", 101))
	// The in-guest agent is enrolled, online, and reported its own facts.
	e.exec(`INSERT INTO agents (asset_id, token_prefix, token_hash, last_seen_at) VALUES ($1, 'ida_x', '\x01', now())`, vm.ID)
	e.exec(`UPDATE assets SET memory_bytes = 2000000000, disk_bytes = 30000000000 WHERE id = $1`, vm.ID)
	e.drain()

	// The node's view of the hardware does not overwrite the agent's.
	inv.Guests[0].State = "paused"
	e.apply(node, inv, discovery.ApplyOptions{})
	got := e.asset(vm.ID)
	if *got.MemoryBytes != 2000000000 || *got.DiskBytes != 30000000000 || got.State != "paused" {
		t.Fatalf("guest with agent = %+v", got)
	}

	// Live metrics come from the in-guest agent only; the state still follows the hypervisor.
	err := e.rec.ApplyGuestReports(e.ctx, node, []protocol.GuestReport{{ExternalRef: vm.Ref(), State: "running", CPUPercent: 3}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM metric_samples WHERE asset_id = $1`, vm.ID); n != 0 {
		t.Fatal("hypervisor sample written for a guest whose agent is online")
	}
	if _, ok := e.deps.Live.Get(vm.ID); ok {
		t.Fatal("live cache overwritten")
	}
	if st := e.asset(vm.ID).State; st != "running" {
		t.Fatalf("state = %q", st)
	}

	// Agent offline: the hypervisor view fills the gap.
	e.exec(`UPDATE agents SET last_seen_at = now() - interval '1 hour' WHERE asset_id = $1`, vm.ID)
	if err := e.rec.ApplyGuestReports(e.ctx, node, []protocol.GuestReport{{ExternalRef: vm.Ref(), State: "running"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM metric_samples WHERE asset_id = $1`, vm.ID); n != 1 {
		t.Fatal("no fallback sample while the in-guest agent is offline")
	}
}
