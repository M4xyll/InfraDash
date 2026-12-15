package monitoring

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
)

func TestMonitorCRUD(t *testing.T) {
	h := newHarness(t)
	srv := h.insertAsset("server", "srv-1", nil, "")

	// create with defaults: exact JSON shape, nulls never omitted
	res := h.admin.Do(http.MethodPost, "/api/v1/monitors", map[string]any{
		"name": " Web ", "type": "http", "target": "https://example.com/health", "asset_id": srv,
	}).Expect(t, http.StatusCreated)
	assertExactKeys(t, "monitor", res.Body, monitorKeys...)
	var raw map[string]json.RawMessage
	res.JSON(t, &raw)
	for _, k := range []string{"port", "last_checked_at", "last_latency_ms", "status_changed_at", "uptime_24h", "uptime_7d"} {
		if string(raw[k]) != "null" {
			t.Fatalf("%s should be null, got %s", k, raw[k])
		}
	}
	assertExactKeys(t, "asset ref", raw["asset"], "id", "kind", "name", "status")
	var web Monitor
	res.JSON(t, &web)
	if web.Name != "Web" || web.Status != statusUnknown || web.IntervalSeconds != 30 || web.TimeoutMS != 5000 ||
		web.FailureThreshold != 3 || web.HTTPMethod != "GET" || web.ExpectedStatus != "200-399" || !web.VerifyTLS ||
		!web.Enabled || web.Asset == nil || web.Asset.ID != srv || web.Asset.Kind != "server" {
		t.Fatalf("unexpected monitor %+v", web)
	}

	ping := h.createMonitor(map[string]any{"name": "ping", "type": "icmp", "target": "10.0.0.1", "enabled": false})
	if ping.Status != statusPaused || ping.Asset != nil {
		t.Fatalf("disabled monitor must start paused: %+v", ping)
	}
	db := h.createMonitor(map[string]any{"name": "db", "type": "tcp", "target": "DB.lan", "port": 5432, "interval_seconds": 60, "timeout_ms": 1000, "failure_threshold": 1})
	if db.Target != "db.lan" || db.Port == nil || *db.Port != 5432 {
		t.Fatalf("tcp monitor %+v", db)
	}

	// validation
	bad := []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"name": "x", "type": "tcp", "target": "10.0.0.1"}, "port"},
		{map[string]any{"name": "x", "type": "http", "target": "http://169.254.169.254/latest/"}, "target"},
		{map[string]any{"name": "x", "type": "http", "target": "http://u:p@example.com/"}, "target"},
		{map[string]any{"name": "x", "type": "icmp", "target": "fe80::1"}, "target"},
		{map[string]any{"name": "x", "type": "icmp", "target": "100.100.100.200"}, "target"},
		{map[string]any{"name": "x", "type": "http", "target": "https://a.b", "expected_status": "2xx"}, "expected_status"},
		{map[string]any{"name": "x", "type": "http", "target": "https://a.b", "interval_seconds": 5}, "interval_seconds"},
		{map[string]any{"name": "x", "type": "icmp", "target": "10.0.0.1", "asset_id": "6f1c3a52-9d0b-4c33-8a8e-0f3a3c1e2b4d"}, "asset_id"},
		{map[string]any{"name": "", "type": "icmp", "target": "10.0.0.1"}, "name"},
	}
	for _, b := range bad {
		r := h.admin.Do(http.MethodPost, "/api/v1/monitors", b.body).Expect(t, http.StatusUnprocessableEntity)
		var e struct {
			Error struct {
				Details map[string]string `json:"details"`
			} `json:"error"`
		}
		r.JSON(t, &e)
		if e.Error.Details[b.field] == "" {
			t.Fatalf("expected error on %s for %v, got %s", b.field, b.body, r.Body)
		}
	}
	h.admin.Do(http.MethodPost, "/api/v1/monitors", map[string]any{"name": "x", "type": "icmp", "target": "10.0.0.1", "bogus": 1}).
		Expect(t, http.StatusUnprocessableEntity)

	// list + filters
	var list httpx.List[Monitor]
	h.admin.Do(http.MethodGet, "/api/v1/monitors", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 3 || len(list.Items) != 3 || list.Items[0].Name != "db" || list.Limit != 50 {
		t.Fatalf("list %+v", list)
	}
	filters := map[string]int{
		"asset_id=" + srv:    1,
		"type=tcp":           1,
		"status=paused":      1,
		"status=unknown":     2,
		"q=example":          1,
		"q=PIN":              1,
		"q=%25":              0,
		"limit=1&offset=2":   1,
		"type=tcp&q=nomatch": 0,
	}
	for qs, want := range filters {
		var l httpx.List[Monitor]
		h.admin.Do(http.MethodGet, "/api/v1/monitors?"+qs, nil).Expect(t, http.StatusOK).JSON(t, &l)
		if len(l.Items) != want {
			t.Errorf("%s: %d items, want %d", qs, len(l.Items), want)
		}
	}
	empty := h.admin.Do(http.MethodGet, "/api/v1/monitors?type=icmp&q=zzz", nil).Expect(t, http.StatusOK)
	if !strings.Contains(string(empty.Body), `"items":[]`) {
		t.Fatalf("empty list must encode []: %s", empty.Body)
	}
	h.admin.Do(http.MethodGet, "/api/v1/monitors?type=dns", nil).Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodGet, "/api/v1/monitors?asset_id=nope", nil).Expect(t, http.StatusUnprocessableEntity)

	// get / 404
	var got Monitor
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+web.ID, nil).Expect(t, http.StatusOK).JSON(t, &got)
	if got.ID != web.ID {
		t.Fatalf("get %+v", got)
	}
	h.admin.Do(http.MethodGet, "/api/v1/monitors/6f1c3a52-9d0b-4c33-8a8e-0f3a3c1e2b4d", nil).Expect(t, http.StatusNotFound)
	h.admin.Do(http.MethodGet, "/api/v1/monitors/not-a-uuid", nil).Expect(t, http.StatusNotFound)

	// patch: rename, detach asset, switch type (port dropped)
	sub := h.subscribe(events.MonitorStatusChanged)
	var upd Monitor
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+web.ID, map[string]any{"name": "Web 2", "asset_id": nil, "http_keyword": "ok"}).
		Expect(t, http.StatusOK).JSON(t, &upd)
	if upd.Name != "Web 2" || upd.Asset != nil || upd.HTTPKeyword != "ok" || upd.Type != "http" {
		t.Fatalf("patch %+v", upd)
	}
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+web.ID, map[string]any{"http_method": "HEAD"}).Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+db.ID, map[string]any{"type": "icmp"}).Expect(t, http.StatusOK).JSON(t, &upd)
	if upd.Type != "icmp" || upd.Port != nil {
		t.Fatalf("type switch %+v", upd)
	}

	// disable → paused (+ status event), enable → unknown
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+web.ID, map[string]any{"enabled": false}).Expect(t, http.StatusOK).JSON(t, &upd)
	if upd.Status != statusPaused || upd.Enabled || upd.StatusChangedAt == nil {
		t.Fatalf("disable %+v", upd)
	}
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+web.ID, map[string]any{"enabled": true}).Expect(t, http.StatusOK).JSON(t, &upd)
	if upd.Status != statusUnknown || !upd.Enabled {
		t.Fatalf("enable %+v", upd)
	}
	var n int
	h.scalar(&n, `SELECT count(*) FROM status_events WHERE monitor_id = $1`, web.ID)
	if n != 2 {
		t.Fatalf("%d monitor status events, want 2", n)
	}
	if evs := drain(sub); len(evs) != 2 {
		t.Fatalf("%d monitor.status_changed events, want 2", len(evs))
	}

	// delete
	h.admin.Do(http.MethodDelete, "/api/v1/monitors/"+ping.ID, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/monitors/"+ping.ID, nil).Expect(t, http.StatusNotFound)
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+ping.ID, nil).Expect(t, http.StatusNotFound)

	// audit
	for action, want := range map[string]int{"monitor.create": 3, "monitor.update": 4, "monitor.delete": 1} {
		if got := authtest.CountAudit(t, h.pool, action, true); got != want {
			t.Errorf("audit %s: %d, want %d", action, got, want)
		}
	}

	// scheduler input: only enabled monitors
	items, err := listEnabledSchedule(context.Background(), h.pool)
	if err != nil || len(items) != 2 {
		t.Fatalf("schedule items %v %v", items, err)
	}
}

func TestMonitorPermissions(t *testing.T) {
	h := newHarness(t)
	mon := h.createMonitor(map[string]any{"name": "m", "type": "icmp", "target": "10.0.0.1"})

	// viewer session: read ok, every write forbidden
	hash, err := h.svc.HashPassword(context.Background(), "Viewer-Pass-2026!")
	if err != nil {
		t.Fatal(err)
	}
	h.exec(`INSERT INTO users (email, username, password_hash, role_id) VALUES ('v@example.test', 'viewer1', $1, $2)`,
		hash, authtest.RoleID(t, h.pool, "viewer"))
	viewer, _ := authtest.Login(t, h.h, "viewer1", "Viewer-Pass-2026!")

	reader := authtest.NewClient(t, h.h)
	reader.Bearer = authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"monitoring:read"})
	nobody := authtest.NewClient(t, h.h)
	nobody.Bearer = authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"assets:read"})

	reads := []string{"/api/v1/monitors", "/api/v1/monitors/" + mon.ID, "/api/v1/monitors/" + mon.ID + "/results",
		"/api/v1/status/summary", "/api/v1/status/events"}
	for _, c := range []*authtest.Client{viewer, reader} {
		for _, p := range reads {
			c.Do(http.MethodGet, p, nil).Expect(t, http.StatusOK)
		}
		c.Do(http.MethodPost, "/api/v1/monitors", map[string]any{"name": "x", "type": "icmp", "target": "10.0.0.2"}).Expect(t, http.StatusForbidden)
		c.Do(http.MethodPatch, "/api/v1/monitors/"+mon.ID, map[string]any{"name": "y"}).Expect(t, http.StatusForbidden)
		c.Do(http.MethodDelete, "/api/v1/monitors/"+mon.ID, nil).Expect(t, http.StatusForbidden)
		c.Do(http.MethodPost, "/api/v1/monitors/"+mon.ID+"/check", nil).Expect(t, http.StatusForbidden)
	}
	for _, p := range reads {
		nobody.Do(http.MethodGet, p, nil).Expect(t, http.StatusForbidden)
	}
	authtest.NewClient(t, h.h).Do(http.MethodGet, "/api/v1/monitors", nil).Expect(t, http.StatusUnauthorized)

	// cookie session without CSRF header is rejected on writes
	noCSRF := *h.admin
	noCSRF.CSRF = ""
	if r := noCSRF.Do(http.MethodDelete, "/api/v1/monitors/"+mon.ID, nil); r.Status != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d", r.Status)
	}
}
