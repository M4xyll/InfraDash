package monitoring

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

func TestStatusEngine(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.mod.startedAt = time.Now().Add(-time.Hour) // server up long enough to judge agents

	online := h.insertAsset("server", "online", nil, "")
	h.insertAgent(online, dur(5*time.Second))
	offline := h.insertAsset("server", "offline", nil, "")
	h.insertAgent(offline, dur(10*time.Minute))
	never := h.insertAsset("server", "never-seen", nil, "")
	h.insertAgent(never, nil)
	revoked := h.insertAsset("server", "revoked", nil, "")
	agRevoked := h.insertAgent(revoked, dur(time.Hour))
	h.exec(`UPDATE agents SET status = 'revoked' WHERE id = $1`, agRevoked)
	maint := h.insertAsset("server", "maint", nil, "maintenance = true")
	h.insertAgent(maint, dur(time.Hour))
	vmRunning := h.insertAsset("vm", "vm-running", &online, "source = 'proxmox', discovered_state = 'running'")
	vmStopped := h.insertAsset("vm", "vm-stopped", &online, "source = 'proxmox', discovered_state = 'stopped'")
	ctExited := h.insertAsset("container", "ct-exited", &vmRunning, "source = 'agent', discovered_state = 'exited'")
	vmPaused := h.insertAsset("vm", "vm-paused", &online, "source = 'proxmox', discovered_state = 'paused'")
	mixed := h.insertAsset("server", "mixed", nil, "")
	m1 := h.createMonitor(map[string]any{"name": "m1", "type": "icmp", "target": "10.0.0.1", "asset_id": mixed})
	m2 := h.createMonitor(map[string]any{"name": "m2", "type": "icmp", "target": "10.0.0.2", "asset_id": mixed})
	m3 := h.createMonitor(map[string]any{"name": "m3", "type": "icmp", "target": "10.0.0.3", "asset_id": mixed})
	h.exec(`UPDATE monitors SET status = 'up' WHERE id = $1`, m1.ID)
	h.exec(`UPDATE monitors SET status = 'down' WHERE id = ANY($1::uuid[])`, []string{m2.ID, m3.ID})
	// a stopped guest watched by an up monitor: the discovery signal is ignored
	vmWatched := h.insertAsset("vm", "vm-watched", &online, "source = 'proxmox', discovered_state = 'stopped'")
	mw := h.createMonitor(map[string]any{"name": "mw", "type": "icmp", "target": "10.0.0.4", "asset_id": vmWatched})
	h.exec(`UPDATE monitors SET status = 'up' WHERE id = $1`, mw.ID)
	// disabled monitors do not count
	bare := h.insertAsset("server", "bare", nil, "")
	h.createMonitor(map[string]any{"name": "off", "type": "icmp", "target": "10.0.0.5", "asset_id": bare, "enabled": false})

	sub := h.subscribe(events.AssetStatusChanged)
	n, err := h.mod.evaluateAssets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		online:    {assetUp, "agent online"},
		offline:   {assetDown, "agent offline"},
		never:     {assetDown, "agent offline"},
		revoked:   {assetUnknown, "no agent, monitor or discovery signal"},
		maint:     {assetMaintenance, "maintenance mode"},
		vmRunning: {assetUp, "running"},
		vmStopped: {assetDown, "stopped"},
		ctExited:  {assetDown, "exited"},
		vmPaused:  {assetUnknown, "discovered state: paused"},
		mixed:     {assetDegraded, "2/3 monitors down"},
		vmWatched: {assetUp, "monitor up"},
		bare:      {assetUnknown, "no agent, monitor or discovery signal"},
	}
	checkStatuses := func() {
		t.Helper()
		for id, w := range want {
			var status, reason string
			var changedAt *time.Time
			h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, id)
			h.scalar(&reason, `SELECT status_reason FROM assets WHERE id = $1`, id)
			h.scalar(&changedAt, `SELECT status_changed_at FROM assets WHERE id = $1`, id)
			if status != w[0] || reason != w[1] {
				t.Errorf("asset %s: (%s, %q), want (%s, %q)", id, status, reason, w[0], w[1])
			}
			if (status != assetUnknown) != (changedAt != nil) {
				t.Errorf("asset %s: status_changed_at %v for status %s", id, changedAt, status)
			}
		}
	}
	checkStatuses()
	// unknown → unknown with a new reason is not a transition
	if n != 9 {
		t.Fatalf("%d transitions, want 9", n)
	}
	evs := drain(sub)
	if len(evs) != 9 {
		t.Fatalf("%d asset.status_changed events, want 9", len(evs))
	}
	for _, e := range evs {
		d := e.Data.(events.AssetStatusChangedData)
		if d.AssetID == mixed && (d.From != assetUnknown || d.To != assetDegraded || d.Kind != "server" || d.Name != "mixed" || d.Reason != "2/3 monitors down") {
			t.Fatalf("event %+v", d)
		}
	}
	var stored int
	h.scalar(&stored, `SELECT count(*) FROM status_events WHERE asset_id IS NOT NULL`)
	if stored != 9 {
		t.Fatalf("%d asset status events, want 9", stored)
	}

	// steady state: a second pass writes nothing and publishes nothing
	if n, err := h.mod.evaluateAssets(ctx); err != nil || n != 0 {
		t.Fatalf("second pass: %d transitions, %v", n, err)
	}
	if evs := drain(sub); len(evs) != 0 {
		t.Fatalf("second pass published %d events", len(evs))
	}

	// a reason-only change updates the row without a transition
	h.exec(`UPDATE monitors SET status = 'up' WHERE id = $1`, m2.ID)
	if n, _ := h.mod.evaluateAssets(ctx); n != 0 {
		t.Fatalf("reason change counted as transition: %d", n)
	}
	want[mixed] = [2]string{assetDegraded, "1/3 monitors down"}
	checkStatuses()

	// recovery and maintenance toggles are transitions
	h.exec(`UPDATE monitors SET status = 'up' WHERE id = $1`, m3.ID)
	h.exec(`UPDATE agents SET last_seen_at = now() WHERE asset_id = $1`, offline)
	h.exec(`UPDATE assets SET maintenance = false WHERE id = $1`, maint)
	if n, _ := h.mod.evaluateAssets(ctx); n != 3 {
		t.Fatalf("recovery: %d transitions, want 3", n)
	}
	want[mixed] = [2]string{assetUp, "3/3 monitors up"}
	want[offline] = [2]string{assetUp, "agent online"}
	want[maint] = [2]string{assetDown, "agent offline"}
	checkStatuses()

	// server just restarted: agents that could not report yet are not
	// flapped to down (their stored status is kept)...
	h.mod.startedAt = time.Now()
	h.exec(`UPDATE agents SET last_seen_at = now() - interval '10 minutes' WHERE asset_id = $1`, online)
	if n, _ := h.mod.evaluateAssets(ctx); n != 0 {
		t.Fatalf("pending agents flapped: %d transitions", n)
	}
	checkStatuses()
	// ...but real changes are still recorded on that first pass.
	h.exec(`UPDATE assets SET maintenance = true WHERE id = $1`, online)
	if n, _ := h.mod.evaluateAssets(ctx); n != 1 {
		t.Fatalf("maintenance during grace: %d transitions, want 1", n)
	}
}

func TestStatusSummaryAndEvents(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.mod.startedAt = time.Now().Add(-time.Hour)

	loc := ""
	h.scalar(&loc, `INSERT INTO locations (name, kind) VALUES ('DC1', 'datacenter') RETURNING id`)
	old := h.insertAsset("server", "old-down", nil, "location_id = $2, tags = '{prod}', attributes = '{\"rack\":\"A1\"}'", loc)
	h.insertAgent(old, dur(time.Hour))
	h.exec(`INSERT INTO ip_addresses (address, status, asset_id, is_primary) VALUES
		('2001:db8::10', 'assigned', $1, true), ('10.0.0.20', 'assigned', $1, false), ('10.0.0.10', 'reserved', $1, false)`, old)
	recent := h.insertAsset("server", "recent-down", nil, "")
	h.insertAgent(recent, dur(time.Hour))
	ok := h.insertAsset("server", "fine", nil, "")
	h.insertAgent(ok, dur(time.Second))
	mon := h.createMonitor(map[string]any{"name": "web", "type": "http", "target": "https://example.com", "asset_id": ok})
	h.createMonitor(map[string]any{"name": "paused", "type": "icmp", "target": "10.0.0.9", "enabled": false})

	if _, err := h.mod.evaluateAssets(ctx); err != nil {
		t.Fatal(err)
	}
	h.exec(`UPDATE assets SET status_changed_at = now() - interval '2 hours' WHERE id = $1`, old)
	h.mod.live.Set(events.LiveMetrics{AssetID: old, TS: time.Now(), CPUPct: ptr(42.0)})
	if _, err := h.mod.checkAndRecord(ctx, &mon); err != nil {
		t.Fatal(err)
	}

	res := h.admin.Do(http.MethodGet, "/api/v1/status/summary", nil).Expect(t, http.StatusOK)
	assertExactKeys(t, "summary", res.Body, "assets", "monitors", "agents", "problems")
	var raw map[string]json.RawMessage
	res.JSON(t, &raw)
	assertExactKeys(t, "assets", raw["assets"], "up", "down", "degraded", "unknown", "maintenance", "monitoring_off", "total")
	assertExactKeys(t, "monitors", raw["monitors"], "up", "down", "unknown", "paused", "total")
	assertExactKeys(t, "agents", raw["agents"], "total", "online", "offline")
	var s StatusSummary
	res.JSON(t, &s)
	if s.Assets["down"] != 2 || s.Assets["up"] != 1 || s.Assets["total"] != 3 || s.Assets["degraded"] != 0 {
		t.Fatalf("asset counts %v", s.Assets)
	}
	if s.Monitors["up"] != 1 || s.Monitors["paused"] != 1 || s.Monitors["total"] != 2 {
		t.Fatalf("monitor counts %v", s.Monitors)
	}
	if s.Agents.Total != 3 || s.Agents.Online != 1 || s.Agents.Offline != 2 {
		t.Fatalf("agent counts %+v", s.Agents)
	}
	if len(s.Problems) != 2 || s.Problems[0].ID != old || s.Problems[1].ID != recent {
		t.Fatalf("problems must be longest first: %+v", s.Problems)
	}
	p := s.Problems[0]
	if p.DurationSeconds < 7190 || p.PrimaryIP == nil || *p.PrimaryIP != "10.0.0.20" || p.Location == nil ||
		p.Location.Name != "DC1" || p.Agent == nil || p.Agent.Online || p.Agent.LastSeenAt == nil ||
		p.Live == nil || *p.Live.CPUPct != 42 || p.Attributes["rack"] != "A1" || len(p.Tags) != 1 {
		t.Fatalf("problem asset %+v", p)
	}
	var problems []json.RawMessage
	if err := json.Unmarshal(raw["problems"], &problems); err != nil {
		t.Fatal(err)
	}
	assetKeys := []string{"id", "kind", "subtype", "parent_id", "location_id", "name", "hostname", "description", "tags",
		"provider", "os", "cpu_model", "cpu_cores", "memory_bytes", "disk_bytes", "bandwidth_capacity_mbps", "hypervisor",
		"image", "source", "external_ref", "discovered_state", "status", "status_reason", "status_changed_at", "maintenance",
		"monitoring", "monthly_cost_cents", "currency", "management_url", "attributes", "primary_ip", "agent", "parent", "location",
		"children_count", "live", "created_at", "updated_at", "duration_seconds"}
	assertExactKeys(t, "problem", problems[1], assetKeys...)

	// events: newest first, filters, monitor events carry the monitor's asset
	var list httpx.List[StatusEvent]
	r := h.admin.Do(http.MethodGet, "/api/v1/status/events", nil).Expect(t, http.StatusOK)
	r.JSON(t, &list)
	if list.Total != 4 || len(list.Items) != 4 {
		t.Fatalf("events %+v", list)
	}
	var rawList struct {
		Items []json.RawMessage `json:"items"`
	}
	r.JSON(t, &rawList)
	assertExactKeys(t, "event", rawList.Items[0], "id", "asset", "monitor", "from_status", "to_status", "reason", "occurred_at")
	first := list.Items[0]
	if first.Monitor == nil || first.Monitor.ID != mon.ID || first.Asset == nil || first.Asset.ID != ok || first.ToStatus != statusUp {
		t.Fatalf("newest event %+v", first)
	}
	cases := map[string]int{
		"asset_id=" + ok:       2, // the asset's own transition + its monitor's
		"asset_id=" + old:      1,
		"monitor_id=" + mon.ID: 1,
		"from=" + time.Now().Add(time.Hour).UTC().Format(time.RFC3339): 0,
		"to=" + time.Now().Add(time.Hour).UTC().Format(time.RFC3339):   4,
		"limit=1&offset=1": 1,
	}
	for qs, want := range cases {
		var l httpx.List[StatusEvent]
		h.admin.Do(http.MethodGet, "/api/v1/status/events?"+qs, nil).Expect(t, http.StatusOK).JSON(t, &l)
		if len(l.Items) != want {
			t.Errorf("%s: %d events, want %d", qs, len(l.Items), want)
		}
	}
	h.admin.Do(http.MethodGet, "/api/v1/status/events?from=yesterday", nil).Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodGet, "/api/v1/status/events?from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z", nil).
		Expect(t, http.StatusUnprocessableEntity)
}

// A disabled asset (assets.monitoring=false) is evaluated as
// "monitoring_off" whatever its other signals — its agent going offline or
// its monitors failing never raise a down — and returns to its real status
// when monitoring is enabled again.
func TestMonitoringDisabledAsset(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.mod.startedAt = time.Now().Add(-time.Hour)
	asset := h.insertAsset("server", "unmonitored", nil, "")
	h.insertAgent(asset, dur(time.Hour)) // offline: would be down

	h.exec(`UPDATE assets SET monitoring = false WHERE id = $1`, asset)
	if _, err := h.mod.evaluateAssets(ctx); err != nil {
		t.Fatal(err)
	}
	var status, reason string
	h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, asset)
	h.scalar(&reason, `SELECT status_reason FROM assets WHERE id = $1`, asset)
	if status != assetMonitoringOff || reason != "monitoring disabled" {
		t.Fatalf("disabled: status = %s (%s), want monitoring_off (monitoring disabled)", status, reason)
	}

	h.exec(`UPDATE assets SET monitoring = true WHERE id = $1`, asset)
	if _, err := h.mod.evaluateAssets(ctx); err != nil {
		t.Fatal(err)
	}
	h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, asset)
	h.scalar(&reason, `SELECT status_reason FROM assets WHERE id = $1`, asset)
	if status != assetDown || reason != "agent offline" {
		t.Fatalf("re-enabled: status = %s (%s), want down (agent offline)", status, reason)
	}
}
