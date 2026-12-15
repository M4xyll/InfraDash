package views_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/modules/views"
)

type searchFixture struct {
	web01, webVM, app, subnet, freeIP, target, monitor string
}

func seedSearch(h *harness) searchFixture {
	var f searchFixture
	h.exec(`INSERT INTO locations (name, kind, city) VALUES ('Webfarm Lyon', 'datacenter', 'Lyon'), ('Other', 'office', 'Nantes')`)
	f.web01 = h.asset("server", "web-01", "up", "", "")
	h.exec(`UPDATE assets SET hostname = 'web-01.example.net' WHERE id = $1`, f.web01)
	db := h.asset("server", "db-1", "down", "", "")
	h.exec(`UPDATE assets SET hostname = 'webdb.internal' WHERE id = $1`, db)
	f.webVM = h.asset("vm", "web", "up", f.web01, "")
	f.app = h.asset("container", "app", "up", f.webVM, "")
	h.exec(`UPDATE assets SET tags = '{web,frontend}' WHERE id = $1`, f.app)
	h.asset("server", "unrelated", "up", "", "")
	f.subnet = h.id(`INSERT INTO ip_subnets (cidr, name) VALUES ('10.20.0.0/24', 'Web servers') RETURNING id`)
	h.exec(`INSERT INTO ip_addresses (subnet_id, address, status, asset_id) VALUES ($1, '10.20.0.5', 'assigned', $2)`, f.subnet, f.web01)
	f.freeIP = h.id(`INSERT INTO ip_addresses (subnet_id, address, status) VALUES ($1, '10.20.0.6', 'reserved') RETURNING id`, f.subnet)
	f.target = h.id(`INSERT INTO backup_targets (name, type, provider) VALUES ('web-backups', 'storage_box', 'Hetzner') RETURNING id`)
	f.monitor = h.id(`INSERT INTO monitors (name, type, target, status) VALUES ('Web check', 'http', 'https://shop.example.org', 'up') RETURNING id`)
	return f
}

func search(t *testing.T, c *authtest.Client, q string, extra ...string) []views.SearchResult {
	t.Helper()
	path := "/api/v1/search?q=" + url.QueryEscape(q)
	if len(extra) > 0 {
		path += "&" + strings.Join(extra, "&")
	}
	res := c.Do(http.MethodGet, path, nil).Expect(t, http.StatusOK)
	var out struct {
		Items []json.RawMessage `json:"items"`
	}
	res.JSON(t, &out)
	if out.Items == nil {
		t.Fatalf("items must be a list: %s", res.Body)
	}
	results := make([]views.SearchResult, len(out.Items))
	for i, raw := range out.Items {
		assertExactKeys(t, "SearchResult", raw, "type", "id", "label", "sublabel", "status", "url")
		if err := json.Unmarshal(raw, &results[i]); err != nil {
			t.Fatal(err)
		}
	}
	return results
}

func summary(results []views.SearchResult) []string {
	out := make([]string, len(results))
	for i, r := range results {
		out[i] = r.Type + ":" + r.Label
	}
	return out
}

func TestSearchRankingAndLinks(t *testing.T) {
	h := newHarness(t)
	f := seedSearch(h)
	a := h.admin

	got := search(t, a, "Web")
	want := []string{
		"asset:app", "asset:web", // exact: tag, name
		"asset:db-1", "asset:web-01", // prefix: hostname, name
		"location:Webfarm Lyon", "subnet:10.20.0.0/24", "backup_target:web-backups", "monitor:Web check",
	}
	if strings.Join(summary(got), "|") != strings.Join(want, "|") {
		t.Fatalf("results\n got %v\nwant %v", summary(got), want)
	}
	byLabel := map[string]views.SearchResult{}
	for _, r := range got {
		byLabel[r.Label] = r
	}
	if r := byLabel["web"]; r.URL != "/assets/"+f.webVM || r.ID != f.webVM || deref(r.Status) != "up" || r.Sublabel != "vm" {
		t.Fatalf("vm result %+v", r)
	}
	if r := byLabel["Webfarm Lyon"]; r.URL != "/locations" || r.Status != nil || r.Sublabel != "datacenter · Lyon" {
		t.Fatalf("location result %+v", r)
	}
	if r := byLabel["10.20.0.0/24"]; r.URL != "/ipam/subnets/"+f.subnet || r.Sublabel != "Web servers" {
		t.Fatalf("subnet result %+v", r)
	}
	if r := byLabel["web-backups"]; r.URL != "/backups" || r.Sublabel != "storage_box · Hetzner" {
		t.Fatalf("backup target result %+v", r)
	}
	if r := byLabel["Web check"]; r.URL != "/monitoring/"+f.monitor || deref(r.Status) != "up" {
		t.Fatalf("monitor result %+v", r)
	}

	if got := search(t, a, "web", "limit=3"); len(got) != 3 {
		t.Fatalf("limit=3 returned %d", len(got))
	}

	// Addresses: textual prefix, assigned ones link to their asset.
	got = search(t, a, "10.20.0")
	if strings.Join(summary(got), "|") != "subnet:10.20.0.0/24|ip:10.20.0.5|ip:10.20.0.6" {
		t.Fatalf("ip search %v", summary(got))
	}
	if got[1].URL != "/assets/"+f.web01 || deref(got[1].Status) != "assigned" || got[1].Sublabel != "web-01" {
		t.Fatalf("assigned ip %+v", got[1])
	}
	if got[2].URL != "/ipam/subnets/"+f.subnet || got[2].ID != f.freeIP || got[2].Sublabel != "10.20.0.0/24" {
		t.Fatalf("free ip %+v", got[2])
	}
	if got = search(t, a, "10.20.0.6"); len(got) != 1 || got[0].ID != f.freeIP {
		t.Fatalf("exact ip %v", summary(got))
	}

	// LIKE metacharacters are literal.
	if got = search(t, a, "%%"); len(got) != 0 {
		t.Fatalf("%%%% matched %v", summary(got))
	}
	if got = search(t, a, "b_"); len(got) != 0 {
		t.Fatalf("b_ matched %v", summary(got))
	}

	for _, q := range []string{"/api/v1/search", "/api/v1/search?q=w", "/api/v1/search?q=%20w%20",
		"/api/v1/search?q=web&limit=26", "/api/v1/search?q=web&limit=0"} {
		if r := a.Do(http.MethodGet, q, nil); r.Status != 422 || r.ErrorCode() != "validation_failed" {
			t.Fatalf("%s: %d %s", q, r.Status, r.Body)
		}
	}
}

func TestSearchPermissionFiltering(t *testing.T) {
	h := newHarness(t)
	f := seedSearch(h)

	ipamOnly := h.tokenClient("api", identity.PermIPAMRead)
	if got := search(t, ipamOnly, "web"); strings.Join(summary(got), "|") != "subnet:10.20.0.0/24" {
		t.Fatalf("ipam-only search %v", summary(got))
	}
	// Without assets:read an assigned address links to its subnet, not to
	// an asset page the caller cannot open.
	got := search(t, ipamOnly, "10.20.0.5")
	if len(got) != 1 || got[0].URL != "/ipam/subnets/"+f.subnet {
		t.Fatalf("ipam-only ip %+v", got)
	}

	assetsOnly := h.tokenClient("api", identity.PermAssetsRead)
	for _, r := range search(t, assetsOnly, "web") {
		if r.Type != "asset" && r.Type != "location" {
			t.Fatalf("assets-only caller got %s", r.Type)
		}
	}
	if got := search(t, assetsOnly, "10.20"); len(got) != 0 {
		t.Fatalf("assets-only caller got addresses %v", summary(got))
	}

	monitorsOnly := h.tokenClient("api", identity.PermMonitoringRead, identity.PermStorageRead)
	if got := search(t, monitorsOnly, "web"); strings.Join(summary(got), "|") != "backup_target:web-backups|monitor:Web check" {
		t.Fatalf("storage+monitoring search %v", summary(got))
	}

	kiosk := h.tokenClient("kiosk", identity.PermOverviewRead)
	res := kiosk.Do(http.MethodGet, "/api/v1/search?q=web", nil).Expect(t, http.StatusOK)
	if strings.TrimSpace(string(res.Body)) != `{"items":[]}` {
		t.Fatalf("kiosk search %s", res.Body)
	}

	if got := search(t, h.viewer(), "web"); len(got) != 8 {
		t.Fatalf("viewer search %v", summary(got))
	}
	authtest.NewClient(t, h.h).Do(http.MethodGet, "/api/v1/search?q=web", nil).Expect(t, http.StatusUnauthorized)
}
