package views_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/identity"
)

type graphJSON struct {
	Nodes       []json.RawMessage `json:"nodes"`
	Edges       []json.RawMessage `json:"edges"`
	GeneratedAt string            `json:"generated_at"`
}

type nodeJSON struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	RefID  *string        `json:"ref_id"`
	Label  string         `json:"label"`
	Status *string        `json:"status"`
	Parent *string        `json:"parent"`
	Data   map[string]any `json:"data"`
}

type edgeJSON struct {
	ID, Source, Target, Type string
	Data                     map[string]any
}

func fetchGraph(t *testing.T, h *harness, query string) (map[string]nodeJSON, map[string]edgeJSON, graphJSON) {
	t.Helper()
	var g graphJSON
	res := h.admin.Do(http.MethodGet, "/api/v1/topology/graph"+query, nil).Expect(t, http.StatusOK)
	res.JSON(t, &g)
	assertExactKeys(t, "TopologyGraph", res.Body, "nodes", "edges", "generated_at")
	nodes, edges := map[string]nodeJSON{}, map[string]edgeJSON{}
	for _, raw := range g.Nodes {
		assertExactKeys(t, "TopoNode", raw, "id", "type", "ref_id", "label", "sublabel", "status", "parent", "data")
		var n nodeJSON
		if err := json.Unmarshal(raw, &n); err != nil {
			t.Fatal(err)
		}
		nodes[n.ID] = n
	}
	for _, raw := range g.Edges {
		assertExactKeys(t, "TopoEdge", raw, "id", "source", "target", "type", "data")
		var e edgeJSON
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		edges[e.ID] = e
	}
	return nodes, edges, g
}

func TestTopologyGraph(t *testing.T) {
	h := newHarness(t)
	loc := h.location("Paris DC")
	pve := h.asset("server", "pve-01", "up", "", loc)
	vps := h.asset("server", "edge-vps", "down", "", "")
	web := h.asset("vm", "web", "degraded", pve, loc)
	nginx := h.asset("container", "nginx", "up", web, loc)
	h.exec(`UPDATE assets SET bandwidth_capacity_mbps = 1000, tags = '{prod,edge}' WHERE id = $1`, pve)
	h.agent(pve, 1)
	h.agent(vps, 3600)
	subnet := h.id(`INSERT INTO ip_subnets (cidr) VALUES ('203.0.113.0/24') RETURNING id`)
	h.exec(`INSERT INTO ip_addresses (subnet_id, address, status, asset_id, is_primary) VALUES
		($1, '203.0.113.5', 'assigned', $2, false),
		($1, '203.0.113.10', 'assigned', $2, true),
		(NULL, '2001:db8::10', 'assigned', $2, true),
		($1, '203.0.113.20', 'reserved', $3, false)`, subnet, pve, web)
	target := h.id(`INSERT INTO backup_targets (name, type) VALUES ('pbs', 'pbs') RETURNING id`)
	h.exec(`INSERT INTO backup_jobs (target_id, asset_id, name) VALUES ($1, $2, 'daily'), ($1, $2, 'weekly')`, target, web)
	pool := h.id(`INSERT INTO storage_pools (asset_id, name, type, total_bytes, used_bytes) VALUES ($1, 'rpool', 'zfs', 1000, 250) RETURNING id`, pve)
	rx, tx, cpu := int64(400_000_000), int64(100_000_000), 42.0
	h.deps.Live.Set(events.LiveMetrics{AssetID: pve, TS: time.Now(), NetRxBps: &rx, NetTxBps: &tx, CPUPct: &cpu})

	// Default: no containers, backups or pools.
	nodes, edges, g := fetchGraph(t, h, "")
	if len(nodes) != 5 || len(g.Edges) != 4 {
		t.Fatalf("default graph: %d nodes, %d edges", len(nodes), len(g.Edges))
	}
	if _, err := time.Parse(time.RFC3339, g.GeneratedAt); err != nil {
		t.Fatalf("generated_at %q", g.GeneratedAt)
	}
	srv := nodes["server:"+pve]
	if *srv.RefID != pve || *srv.Status != "up" || *srv.Parent != "location:"+loc {
		t.Fatalf("server node %+v", srv)
	}
	if srv.Data["agent_online"] != true || srv.Data["primary_ip"] != "203.0.113.10" || srv.Data["usage_pct"] != 40.0 ||
		srv.Data["cpu_pct"] != 42.0 || srv.Data["children_count"] != 1.0 || srv.Data["capacity_mbps"] != 1000.0 {
		t.Fatalf("server data %v", srv.Data)
	}
	if tags, _ := srv.Data["tags"].([]any); len(tags) != 2 {
		t.Fatalf("tags %v", srv.Data["tags"])
	}
	if v := nodes["server:"+vps]; v.Parent != nil || v.Data["agent_online"] != false {
		t.Fatalf("vps node %+v", v)
	}
	vm := nodes["vm:"+web]
	if _, ok := vm.Data["agent_online"]; ok || *vm.Parent != "server:"+pve {
		t.Fatalf("vm without agent %+v", vm)
	}
	if _, ok := vm.Data["primary_ip"]; ok {
		t.Fatal("a reserved address is not a primary IP")
	}
	if n := nodes["internet"]; n.RefID != nil || n.Status != nil || n.Parent != nil {
		t.Fatalf("internet node %+v", n)
	}
	up := edges["uplink:internet->server:"+pve]
	if up.Data["rx_bps"] != 4e8 || up.Data["tx_bps"] != 1e8 {
		t.Fatalf("uplink %+v", up)
	}
	if _, ok := edges["contains:location:"+loc+"->server:"+pve]; !ok {
		t.Fatal("missing contains edge")
	}

	// Every optional layer.
	nodes, edges, _ = fetchGraph(t, h, "?include=containers,backups,storage")
	for _, id := range []string{"container:" + nginx, "backup_target:" + target, "storage_pool:" + pool} {
		if _, ok := nodes[id]; !ok {
			t.Fatalf("missing node %s", id)
		}
	}
	for _, id := range []string{
		"hosts:vm:" + web + "->container:" + nginx,
		"backup:vm:" + web + "->backup_target:" + target,
		"storage:server:" + pve + "->storage_pool:" + pool,
	} {
		if _, ok := edges[id]; !ok {
			t.Fatalf("missing edge %s", id)
		}
	}
	if nodes["storage_pool:"+pool].Data["usage_pct"] != 25.0 {
		t.Fatalf("pool %+v", nodes["storage_pool:"+pool])
	}

	// Location filter: the server without location disappears.
	nodes, _, _ = fetchGraph(t, h, "?location_id="+loc)
	if _, ok := nodes["server:"+vps]; ok || len(nodes) != 4 {
		t.Fatalf("filtered graph has %d nodes", len(nodes))
	}

	for query, status := range map[string]int{
		"?include=everything": 422,
		"?location_id=nope":   422,
		"?location_id=00000000-0000-4000-8000-000000000000": 404,
	} {
		h.admin.Do(http.MethodGet, "/api/v1/topology/graph"+query, nil).Expect(t, status)
	}

	h.viewer().Do(http.MethodGet, "/api/v1/topology/graph", nil).Expect(t, http.StatusOK)
	h.tokenClient("kiosk", identity.PermOverviewRead).Do(http.MethodGet, "/api/v1/topology/graph", nil).
		Expect(t, http.StatusForbidden)
}

// TestTopologyGraphSpeed builds the graph of 5000 assets end to end (SQL,
// assembly, JSON encoding).
func TestTopologyGraphSpeed(t *testing.T) {
	h := newHarness(t)
	h.exec(`INSERT INTO locations (name) SELECT 'loc-' || g FROM generate_series(1, 20) g`)
	h.exec(`INSERT INTO assets (kind, name, status, location_id, bandwidth_capacity_mbps)
		SELECT 'server', 'srv-' || g, 'up', (SELECT id FROM locations ORDER BY name OFFSET g % 20 LIMIT 1), 1000
		FROM generate_series(1, 500) g`)
	h.exec(`INSERT INTO assets (kind, name, status, parent_id, location_id)
		SELECT 'vm', s.name || '-vm-' || g, 'up', s.id, s.location_id
		FROM assets s CROSS JOIN generate_series(1, 9) g WHERE s.kind = 'server'`)
	h.exec(`INSERT INTO agents (asset_id, token_prefix, token_hash, last_seen_at)
		SELECT id, 'ida_x', decode(md5(id::text), 'hex'), now() FROM assets`)
	h.admin.Do(http.MethodGet, "/api/v1/topology/graph", nil).Expect(t, http.StatusOK) // warm-up
	start := time.Now()
	var g graphJSON
	h.admin.Do(http.MethodGet, "/api/v1/topology/graph?include=containers,backups,storage", nil).
		Expect(t, http.StatusOK).JSON(t, &g)
	elapsed := time.Since(start)
	t.Logf("graph of %d nodes / %d edges in %s", len(g.Nodes), len(g.Edges), elapsed)
	if len(g.Nodes) != 1+20+5000 {
		t.Fatalf("nodes %d", len(g.Nodes))
	}
	if elapsed > 2*time.Second {
		t.Fatalf("graph too slow: %s", elapsed)
	}
}
