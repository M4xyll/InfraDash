package inventory

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/events"
)

func nowUTC() time.Time { return time.Now().UTC() }

var assetKeys = []string{"id", "kind", "subtype", "parent_id", "location_id", "name", "hostname", "description",
	"tags", "provider", "os", "cpu_model", "cpu_cores", "memory_bytes", "disk_bytes", "bandwidth_capacity_mbps",
	"hypervisor", "image", "source", "external_ref", "discovered_state", "status", "status_reason",
	"status_changed_at", "maintenance", "monitoring", "monthly_cost_cents", "currency", "management_url", "attributes",
	"primary_ip", "agent", "parent", "location", "children_count", "live", "created_at", "updated_at"}

func TestAssetJSONShape(t *testing.T) {
	h := newHarness(t)
	loc := h.createLocation("Paris")
	srv := h.createAsset(map[string]any{"kind": "server", "name": "srv", "location_id": loc.ID,
		"cpu_cores": 16, "attributes": map[string]string{"rack": "R1"}, "tags": []string{"Prod"}})
	vm := h.createAsset(map[string]any{"kind": "vm", "name": "vm", "parent_id": srv.ID})

	// Bare manual asset: every nullable field is null, lists are [] and the
	// detail adds exactly the four hierarchy/host-fact lists.
	raw := h.admin.Do(http.MethodGet, "/api/v1/assets/"+vm.ID, nil).Expect(t, http.StatusOK).Body
	m := assertExactKeys(t, "asset detail", raw, append(slices.Clone(assetKeys),
		"ancestors", "children", "interfaces", "filesystems")...)
	for _, k := range []string{"cpu_cores", "memory_bytes", "disk_bytes", "bandwidth_capacity_mbps", "external_ref",
		"status_changed_at", "monthly_cost_cents", "primary_ip", "agent", "live"} {
		if string(m[k]) != "null" {
			t.Errorf("%s = %s, want null", k, m[k])
		}
	}
	for k, want := range map[string]string{"tags": "[]", "attributes": "{}", "children": "[]", "interfaces": "[]",
		"filesystems": "[]", "status": `"unknown"`, "source": `"manual"`, "children_count": "0"} {
		if string(m[k]) != want {
			t.Errorf("%s = %s, want %s", k, m[k], want)
		}
	}
	assertExactKeys(t, "parent", m["parent"], "id", "kind", "name", "status")
	assertExactKeys(t, "location", m["location"], "id", "name")
	var anc []json.RawMessage
	_ = json.Unmarshal(m["ancestors"], &anc)
	if len(anc) != 1 {
		t.Fatalf("ancestors = %s", m["ancestors"])
	}
	assertExactKeys(t, "ancestor", anc[0], "id", "kind", "name", "status")

	// Decorations: agent, primary IP, live sample, interfaces, filesystems.
	h.exec(`INSERT INTO agents (asset_id, token_prefix, token_hash, version, last_seen_at)
		VALUES ($1, 'ida_x', '\x01', '1.2.3', now())`, srv.ID)
	h.exec(`INSERT INTO ip_addresses (address, status, asset_id, is_primary) VALUES
		('2001:db8::1', 'assigned', $1, false), ('10.0.0.9', 'assigned', $1, false),
		('10.0.0.20', 'assigned', $1, false), ('10.0.0.3', 'reserved', $1, false)`, srv.ID)
	h.exec(`INSERT INTO asset_interfaces (asset_id, name, mac, addresses, mtu, is_up, is_uplink)
		VALUES ($1, 'eth0', 'aa:bb:cc:dd:ee:ff', '{10.0.0.9/24}', 1500, true, true)`, srv.ID)
	h.exec(`INSERT INTO asset_filesystems (asset_id, mountpoint, device, fstype, total_bytes, used_bytes)
		VALUES ($1, '/', '/dev/sda1', 'ext4', 100, 40)`, srv.ID)
	cpu := 12.5
	h.deps.Live.Set(events.LiveMetrics{AssetID: srv.ID, TS: nowUTC(), CPUPct: &cpu})

	raw = h.admin.Do(http.MethodGet, "/api/v1/assets/"+srv.ID, nil).Expect(t, http.StatusOK).Body
	var d AssetDetail
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if d.PrimaryIP == nil || *d.PrimaryIP != "10.0.0.9" {
		t.Fatalf("primary_ip = %v, want lowest assigned IPv4", d.PrimaryIP)
	}
	if d.Agent == nil || !d.Agent.Online || d.Agent.Status != "active" || d.Agent.Version != "1.2.3" || d.Agent.LastSeenAt == nil {
		t.Fatalf("agent = %+v", d.Agent)
	}
	if d.Live == nil || d.Live.CPUPct == nil || *d.Live.CPUPct != 12.5 {
		t.Fatalf("live = %+v", d.Live)
	}
	if d.ChildrenCount != 1 || len(d.Children) != 1 || d.Children[0].ID != vm.ID || len(d.Ancestors) != 0 {
		t.Fatalf("hierarchy: count=%d children=%d ancestors=%d", d.ChildrenCount, len(d.Children), len(d.Ancestors))
	}
	if d.Attributes["rack"] != "R1" || !slices.Equal(d.Tags, []string{"prod"}) || d.CPUCores == nil || *d.CPUCores != 16 {
		t.Fatalf("fields = %+v", d.Asset)
	}
	m = assertExactKeys(t, "asset detail", raw, append(slices.Clone(assetKeys),
		"ancestors", "children", "interfaces", "filesystems")...)
	var ifaces, fss, children []json.RawMessage
	_ = json.Unmarshal(m["interfaces"], &ifaces)
	_ = json.Unmarshal(m["filesystems"], &fss)
	_ = json.Unmarshal(m["children"], &children)
	assertExactKeys(t, "interface", ifaces[0], "name", "mac", "addresses", "mtu", "speed_mbps", "is_up",
		"is_uplink", "is_virtual", "rx_bps", "tx_bps", "updated_at")
	assertExactKeys(t, "filesystem", fss[0], "mountpoint", "device", "fstype", "total_bytes", "used_bytes", "updated_at")
	assertExactKeys(t, "child", children[0], assetKeys...)
	agent := assertExactKeys(t, "agent", mustRaw(t, m["agent"]), "id", "status", "online", "version", "last_seen_at")
	var seen time.Time
	if err := json.Unmarshal(agent["last_seen_at"], &seen); err != nil || seen.Location() != time.UTC {
		t.Fatalf("last_seen_at = %s", agent["last_seen_at"])
	}

	// A primary address wins over lower ones.
	h.exec(`UPDATE ip_addresses SET is_primary = true WHERE address = '10.0.0.20'`)
	if a := h.getAsset(srv.ID); a.PrimaryIP == nil || *a.PrimaryIP != "10.0.0.20" {
		t.Fatalf("primary_ip = %v, want the primary one", a.PrimaryIP)
	}
	// IPv4 is preferred even over a primary IPv6 (docs/api.md §3).
	h.exec(`UPDATE ip_addresses SET is_primary = true WHERE address = '2001:db8::1'`)
	if a := h.getAsset(srv.ID); a.PrimaryIP == nil || *a.PrimaryIP != "10.0.0.20" {
		t.Fatalf("primary_ip = %v, want the primary IPv4", a.PrimaryIP)
	}
	// Only IPv6 left: it is used.
	h.exec(`DELETE FROM ip_addresses WHERE family(address) = 4`)
	if a := h.getAsset(srv.ID); a.PrimaryIP == nil || *a.PrimaryIP != "2001:db8::1" {
		t.Fatalf("primary_ip = %v, want the IPv6", a.PrimaryIP)
	}

	// List items have the plain Asset shape.
	var list struct {
		Items []json.RawMessage `json:"items"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/assets", nil).Expect(t, http.StatusOK).JSON(t, &list)
	assertExactKeys(t, "list item", list.Items[0], assetKeys...)
}

func mustRaw(t *testing.T, raw json.RawMessage) json.RawMessage {
	t.Helper()
	if string(raw) == "null" {
		t.Fatal("unexpected null")
	}
	return raw
}

func TestAssetListFilters(t *testing.T) {
	h := newHarness(t)
	paris := h.createLocation("Paris")
	alpha := h.createAsset(map[string]any{"kind": "server", "name": "alpha", "hostname": "alpha.example.com",
		"location_id": paris.ID, "tags": []string{"prod", "db"}, "subtype": "dedicated"})
	bravo := h.createAsset(map[string]any{"kind": "server", "name": "Bravo", "tags": []string{"lab"}})
	web := h.createAsset(map[string]any{"kind": "vm", "name": "web_1", "subtype": "vps", "parent_id": alpha.ID, "tags": []string{"prod"}})
	ct := h.createAsset(map[string]any{"kind": "container", "name": "redis", "parent_id": web.ID})
	h.exec(`UPDATE assets SET status = 'down' WHERE id = $1`, bravo.ID)
	h.exec(`UPDATE assets SET status = 'up' WHERE id = ANY ($1)`, []string{alpha.ID, web.ID})
	h.exec(`UPDATE assets SET source = 'agent' WHERE id = $1`, ct.ID)
	h.exec(`INSERT INTO ip_addresses (address, status, asset_id) VALUES ('203.0.113.7', 'assigned', $1)`, web.ID)

	cases := []struct {
		query string
		want  []string
	}{
		{"", ids(alpha, bravo, ct, web)},
		{"?kind=server", ids(alpha, bravo)},
		{"?subtype=vps", ids(web)},
		{"?parent_id=none", ids(alpha, bravo)},
		{"?parent_id=" + web.ID, ids(ct)},
		{"?location_id=" + paris.ID, ids(alpha, ct, web)},
		{"?location_id=none", ids(bravo)},
		{"?status=down", ids(bravo)},
		{"?tag=prod", ids(alpha, web)},
		{"?tag=PROD&kind=vm", ids(web)},
		{"?source=agent", ids(ct)},
		{"?q=BRA", ids(bravo)},
		{"?q=example.com", ids(alpha)},
		{"?q=203.0.11", ids(web)},
		{"?q=0.113", nil}, // IP matching is a prefix match
		{"?q=db", ids(alpha)},
		{"?q=web_", ids(web)},
		{"?q=%25", nil}, // LIKE wildcards are literal
		{"?sort=-name", ids(web, ct, bravo, alpha)},
		{"?sort=status", ids(bravo, ct, alpha, web)}, // down, unknown, up, up
		{"?sort=kind", ids(alpha, bravo, web, ct)},
		{"?sort=created_at", ids(alpha, bravo, web, ct)},
		{"?sort=-created_at", ids(ct, web, bravo, alpha)},
	}
	for _, c := range cases {
		got, total := h.listIDs(c.query)
		want := c.want
		if want == nil {
			want = []string{}
		}
		if !slices.Equal(got, want) || total != len(want) {
			t.Errorf("GET /assets%s = %v (total %d), want %v", c.query, got, total, want)
		}
	}

	// Pagination keeps the total.
	got, total := h.listIDs("?limit=2&offset=1")
	if total != 4 || !slices.Equal(got, ids(bravo, ct)) {
		t.Fatalf("page = %v total %d", got, total)
	}
	for _, q := range []string{"?sort=hostname", "?kind=router", "?parent_id=xyz", "?limit=1000"} {
		h.admin.Do(http.MethodGet, "/api/v1/assets"+q, nil).Expect(t, http.StatusUnprocessableEntity)
	}
}

func TestTreeAndTags(t *testing.T) {
	h := newHarness(t)
	empty := h.createLocation("Empty")
	paris := h.createLocation("Paris")
	srv := h.createAsset(map[string]any{"kind": "server", "name": "srv", "location_id": paris.ID, "tags": []string{"prod", "db"}})
	vm := h.createAsset(map[string]any{"kind": "vm", "name": "vm", "parent_id": srv.ID, "tags": []string{"prod"}})
	h.createAsset(map[string]any{"kind": "container", "name": "ct", "parent_id": vm.ID})
	lone := h.createAsset(map[string]any{"kind": "server", "name": "lone", "tags": []string{"lab"}})

	raw := h.admin.Do(http.MethodGet, "/api/v1/assets/tree", nil).Expect(t, http.StatusOK).Body
	assertExactKeys(t, "tree", raw, "locations", "unassigned")
	var tree AssetTree
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	if len(tree.Locations) != 2 || tree.Locations[0].Location.ID != empty.ID || len(tree.Locations[0].Assets) != 0 {
		t.Fatalf("locations = %+v", tree.Locations)
	}
	p := tree.Locations[1]
	if p.Location.AssetCount != 3 || len(p.Assets) != 1 || p.Assets[0].ID != srv.ID ||
		p.Assets[0].Children[0].ID != vm.ID || p.Assets[0].Children[0].Children[0].Name != "ct" {
		t.Fatalf("paris = %+v", p)
	}
	if len(tree.Unassigned) != 1 || tree.Unassigned[0].ID != lone.ID {
		t.Fatalf("unassigned = %+v", tree.Unassigned)
	}

	h.admin.Do(http.MethodGet, "/api/v1/assets/tree?location_id="+paris.ID, nil).Expect(t, http.StatusOK).JSON(t, &tree)
	if len(tree.Locations) != 1 || len(tree.Unassigned) != 0 || len(tree.Locations[0].Assets) != 1 {
		t.Fatalf("filtered tree = %+v", tree)
	}
	h.admin.Do(http.MethodGet, "/api/v1/assets/tree?location_id=none", nil).Expect(t, http.StatusOK).JSON(t, &tree)
	if len(tree.Locations) != 0 || len(tree.Unassigned) != 1 {
		t.Fatalf("unassigned-only tree = %+v", tree)
	}
	h.admin.Do(http.MethodGet, "/api/v1/assets/tree?location_id=bad", nil).Expect(t, http.StatusUnprocessableEntity)

	var tags struct {
		Items []TagCount `json:"items"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/assets/tags", nil).Expect(t, http.StatusOK).JSON(t, &tags)
	want := []TagCount{{"prod", 2}, {"db", 1}, {"lab", 1}}
	if !slices.Equal(tags.Items, want) {
		t.Fatalf("tags = %+v, want %+v", tags.Items, want)
	}
}
