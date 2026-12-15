package views

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

var updateGolden = flag.Bool("update", false, "rewrite golden files")

// Fixed ids keep the golden output stable.
const (
	locPar  = "10000000-0000-4000-8000-000000000001"
	locHome = "10000000-0000-4000-8000-000000000002"
	srvPve  = "20000000-0000-4000-8000-000000000001"
	srvNas  = "20000000-0000-4000-8000-000000000002"
	srvVPS  = "20000000-0000-4000-8000-000000000003" // no location
	vmWeb   = "30000000-0000-4000-8000-000000000001"
	ctNginx = "40000000-0000-4000-8000-000000000001"
	ctHost  = "40000000-0000-4000-8000-000000000002" // container directly on a server
	tgtPBS  = "50000000-0000-4000-8000-000000000001"
	tgtS3   = "50000000-0000-4000-8000-000000000002"
	poolZFS = "60000000-0000-4000-8000-000000000001"
)

func fixtureInput() graphInput {
	return graphInput{
		Locations: []graphLocation{
			{ID: locPar, Name: "Paris DC", Kind: "datacenter", City: "Paris", CountryCode: "FR"},
			{ID: locHome, Name: "Homelab", Kind: "homelab"},
		},
		Assets: []graphAsset{
			{ID: srvPve, Kind: "server", Subtype: "dedicated", LocationID: ptr(locPar), Name: "pve-01",
				Hostname: "pve-01.example.net", Tags: []string{"prod"}, Status: "up", CapacityMbps: ptr(int64(1000)),
				ChildrenCount: 2, AgentOnline: ptr(true), PrimaryIP: ptr("203.0.113.10")},
			{ID: srvNas, Kind: "server", Subtype: "nas", LocationID: ptr(locHome), Name: "nas", Status: "down",
				ChildrenCount: 0, AgentOnline: ptr(false)},
			{ID: srvVPS, Kind: "server", Subtype: "other", Name: "edge-vps", Hostname: "edge.example.org", Status: "unknown"},
			{ID: vmWeb, Kind: "vm", Subtype: "vm", ParentID: ptr(srvPve), LocationID: ptr(locPar), Name: "web",
				Status: "degraded", ChildrenCount: 1, PrimaryIP: ptr("10.0.0.20")},
			{ID: ctNginx, Kind: "container", Subtype: "docker", ParentID: ptr(vmWeb), LocationID: ptr(locPar),
				Name: "nginx", Image: "nginx:1.27", Status: "up"},
			{ID: ctHost, Kind: "container", Subtype: "docker", ParentID: ptr(srvPve), LocationID: ptr(locPar),
				Name: "exporter", Status: "up"},
		},
		BackupTargets: []graphBackupTarget{
			{ID: tgtPBS, Name: "pbs", Type: "pbs", LocationID: ptr(locHome), TotalBytes: 4000, UsedBytes: 1000},
			{ID: tgtS3, Name: "offsite", Type: "s3", Provider: "Wasabi"},
		},
		BackupLinks: []graphBackupLink{
			{AssetID: vmWeb, TargetID: tgtPBS},
			{AssetID: vmWeb, TargetID: tgtPBS}, // two jobs, one edge
			{AssetID: ctNginx, TargetID: tgtS3},
		},
		Pools: []graphPool{{ID: poolZFS, Name: "rpool", Type: "zfs", AssetID: ptr(srvPve), TotalBytes: 2000, UsedBytes: 500}},
	}
}

func fixtureLive(assetID string) (events.LiveMetrics, bool) {
	switch assetID {
	case srvPve:
		return events.LiveMetrics{AssetID: srvPve, CPUPct: ptr(12.345), MemUsed: ptr(int64(3)), MemTotal: ptr(int64(8)),
			NetRxBps: ptr(int64(250_000_000)), NetTxBps: ptr(int64(50_000_000))}, true
	case vmWeb:
		return events.LiveMetrics{AssetID: vmWeb, NetRxBps: ptr(int64(1000)), NetTxBps: ptr(int64(0))}, true
	}
	return events.LiveMetrics{}, false
}

var fixtureNow = time.Date(2026, 12, 15, 10, 0, 0, 0, time.FixedZone("CET", 3600))

func encodeGraph(t *testing.T, g TopologyGraph) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

func TestBuildGraphGolden(t *testing.T) {
	g := buildGraph(fixtureInput(), graphOptions{Containers: true, Backups: true, Storage: true}, fixtureLive, fixtureNow)
	got := encodeGraph(t, g)
	path := filepath.Join("testdata", "topology_full.golden.json")
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update to create it): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("graph differs from %s (run go test -run TestBuildGraphGolden -update to accept):\n%s", path, got)
	}
}

// nodeIndex maps node ids to nodes.
func nodeIndex(g TopologyGraph) map[string]TopoNode {
	m := make(map[string]TopoNode, len(g.Nodes))
	for _, n := range g.Nodes {
		m[n.ID] = n
	}
	return m
}

func edgeSet(g TopologyGraph) map[string]TopoEdge {
	m := make(map[string]TopoEdge, len(g.Edges))
	for _, e := range g.Edges {
		m[e.ID] = e
	}
	return m
}

func TestBuildGraphStructure(t *testing.T) {
	g := buildGraph(fixtureInput(), graphOptions{Containers: true, Backups: true, Storage: true}, fixtureLive, fixtureNow)
	nodes, edges := nodeIndex(g), edgeSet(g)

	if len(g.Nodes) != 12 {
		t.Fatalf("want 12 nodes, got %d", len(g.Nodes))
	}
	if g.Nodes[0].ID != internetID || g.Nodes[0].RefID != nil || g.Nodes[0].Status != nil {
		t.Fatalf("internet node first and without ref/status: %+v", g.Nodes[0])
	}
	if !g.GeneratedAt.Equal(fixtureNow) || g.GeneratedAt.Location() != time.UTC {
		t.Fatalf("generated_at %v", g.GeneratedAt)
	}
	pve := nodes["server:"+srvPve]
	if deref(pve.Parent) != "location:"+locPar || deref(pve.Data.UsagePct) != 25 || deref(pve.Data.MemPct) != 37.5 ||
		deref(pve.Data.CPUPct) != 12.35 || deref(pve.Data.PrimaryIP) != "203.0.113.10" {
		t.Fatalf("pve node %+v data %+v", pve, pve.Data)
	}
	if vps := nodes["server:"+srvVPS]; vps.Parent != nil {
		t.Fatalf("server without location must have no parent: %+v", vps)
	}
	for _, id := range []string{
		"uplink:internet->server:" + srvVPS,
		"contains:location:" + locPar + "->server:" + srvPve,
		"hosts:server:" + srvPve + "->vm:" + vmWeb,
		"hosts:vm:" + vmWeb + "->container:" + ctNginx,
		"hosts:server:" + srvPve + "->container:" + ctHost,
		"backup:vm:" + vmWeb + "->backup_target:" + tgtPBS,
		"backup:container:" + ctNginx + "->backup_target:" + tgtS3,
		"storage:server:" + srvPve + "->storage_pool:" + poolZFS,
	} {
		if _, ok := edges[id]; !ok {
			t.Errorf("missing edge %s", id)
		}
	}
	if _, ok := edges["contains:location:"+locPar+"->server:"+srvVPS]; ok {
		t.Error("server without location got a contains edge")
	}
	up := edges["uplink:internet->server:"+srvPve]
	if deref(up.Data.RxBps) != 250_000_000 || deref(up.Data.TxBps) != 50_000_000 {
		t.Fatalf("uplink traffic %+v", up.Data)
	}
	if n := len(g.Edges); n != 11 { // 3 uplinks, 2 contains, 3 hosts, 2 backups, 1 storage
		t.Fatalf("want 11 edges, got %d", n)
	}
}

func TestBuildGraphOptionalLayers(t *testing.T) {
	g := buildGraph(fixtureInput(), graphOptions{}, nil, fixtureNow)
	for _, n := range g.Nodes {
		switch n.Type {
		case nodeContainer, nodeBackupTarget, nodeStoragePool:
			t.Fatalf("layer not requested but present: %s", n.ID)
		}
		if n.Data.RxBps != nil || n.Data.CPUPct != nil {
			t.Fatalf("no live lookup but live data on %s", n.ID)
		}
	}
	if len(g.Nodes) != 7 { // internet, 2 locations, 3 servers, 1 vm
		t.Fatalf("want 7 nodes, got %d", len(g.Nodes))
	}
}

func TestBuildGraphLocationFilter(t *testing.T) {
	g := buildGraph(fixtureInput(), graphOptions{Containers: true, Backups: true, Storage: true, LocationID: locPar},
		fixtureLive, fixtureNow)
	nodes := nodeIndex(g)
	for _, id := range []string{"internet", "location:" + locPar, "server:" + srvPve, "vm:" + vmWeb,
		"container:" + ctNginx, "storage_pool:" + poolZFS,
		"backup_target:" + tgtPBS, // other location, but receives backups from a kept asset
		"backup_target:" + tgtS3} {
		if _, ok := nodes[id]; !ok {
			t.Errorf("missing node %s", id)
		}
	}
	for _, id := range []string{"location:" + locHome, "server:" + srvNas, "server:" + srvVPS} {
		if _, ok := nodes[id]; ok {
			t.Errorf("node %s outside the location filter", id)
		}
	}
	// The PBS target's location is filtered out, so it must not point to it.
	if p := nodes["backup_target:"+tgtPBS].Parent; p != nil {
		t.Errorf("backup target parent %q is not in the graph", *p)
	}
}

func TestBuildGraphJSONShape(t *testing.T) {
	g := buildGraph(graphInput{}, graphOptions{}, nil, fixtureNow)
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"nodes":[{"id":"internet","type":"internet","ref_id":null,"label":"Internet","sublabel":"",` +
		`"status":null,"parent":null,"data":{}}],"edges":[],"generated_at":"2026-12-15T09:00:00Z"}`
	if string(raw) != want {
		t.Fatalf("got  %s\nwant %s", raw, want)
	}
}

// TestBuildGraphLarge guards the "5000 nodes quickly" requirement.
func TestBuildGraphLarge(t *testing.T) {
	in := graphInput{}
	for l := range 20 {
		in.Locations = append(in.Locations, graphLocation{ID: fmt.Sprintf("loc-%d", l), Name: fmt.Sprintf("L%d", l)})
	}
	for s := range 500 {
		sid := fmt.Sprintf("srv-%d", s)
		in.Assets = append(in.Assets, graphAsset{ID: sid, Kind: "server", Name: sid, Status: "up",
			LocationID: ptr(fmt.Sprintf("loc-%d", s%20))})
		for v := range 9 {
			vid := fmt.Sprintf("vm-%d-%d", s, v)
			in.Assets = append(in.Assets, graphAsset{ID: vid, Kind: "vm", Name: vid, Status: "up", ParentID: ptr(sid)})
		}
	}
	start := time.Now()
	g := buildGraph(in, graphOptions{Containers: true}, fixtureLive, fixtureNow)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("building 5000 nodes took %s", elapsed)
	}
	if len(g.Nodes) != 1+20+5000 {
		t.Fatalf("nodes %d", len(g.Nodes))
	}
}

func TestBuildGraphHostlessPools(t *testing.T) {
	const (
		poolCeph = "60000000-0000-4000-8000-000000000002" // shared, used by the web VM
		poolNAS  = "60000000-0000-4000-8000-000000000003" // hostless, in the homelab, unused
		poolLost = "60000000-0000-4000-8000-000000000004" // hostless, no location, unused
	)
	in := fixtureInput()
	in.Pools = append(in.Pools,
		graphPool{ID: poolCeph, Name: "ceph", Type: "ceph", TotalBytes: 100, UsedBytes: 10},
		graphPool{ID: poolNAS, Name: "nfs", Type: "nfs", LocationID: ptr(locHome)},
		graphPool{ID: poolLost, Name: "old", Type: "other"},
	)
	in.PoolLinks = []graphPoolLink{{AssetID: vmWeb, PoolID: poolCeph}, {AssetID: ctNginx, PoolID: poolCeph}}

	g := buildGraph(in, graphOptions{Storage: true}, fixtureLive, fixtureNow)
	nodes, edges := nodeIndex(g), map[string]bool{}
	for _, e := range g.Edges {
		edges[e.ID] = true
	}
	if n, ok := nodes["storage_pool:"+poolCeph]; !ok || n.Parent != nil {
		t.Fatalf("shared pool node = %+v (present %v)", n, ok)
	}
	if !edges["storage:vm:"+vmWeb+"->storage_pool:"+poolCeph] {
		t.Errorf("missing storage edge from the consuming VM: %v", edges)
	}
	if len(edges) != len(g.Edges) {
		t.Errorf("duplicate edges")
	}
	// The container layer is off: its link is dropped, not dangling.
	for _, e := range g.Edges {
		if _, ok := nodes[e.Source]; !ok {
			t.Errorf("edge %s has no source node", e.ID)
		}
	}
	if n := nodes["storage_pool:"+poolNAS]; n.Parent == nil || *n.Parent != "location:"+locHome {
		t.Errorf("hostless pool not grouped by its location: %+v", n)
	}
	if _, ok := nodes["storage_pool:"+poolLost]; !ok {
		t.Errorf("unused hostless pool missing")
	}

	// Location filter: the shared pool stays (used by a kept VM), the others go.
	g = buildGraph(in, graphOptions{Storage: true, LocationID: locPar}, fixtureLive, fixtureNow)
	nodes = nodeIndex(g)
	if _, ok := nodes["storage_pool:"+poolCeph]; !ok {
		t.Errorf("shared pool used in the location filtered out")
	}
	for _, id := range []string{poolNAS, poolLost} {
		if _, ok := nodes["storage_pool:"+id]; ok {
			t.Errorf("pool %s outside the location kept", id)
		}
	}
}
