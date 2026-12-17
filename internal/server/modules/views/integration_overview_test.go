package views_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/internal/server/identity"
	"github.com/M4xyll/InfraDash/internal/server/modules/views"
)

// seedOverview creates a small but complete infrastructure and returns ids
// used by the assertions.
func seedOverview(h *harness) (pve, nas, web string) {
	loc := h.location("Paris DC")
	pve = h.asset("server", "pve-01", "up", "", loc)
	nas = h.asset("server", "nas", "down", "", loc)
	web = h.asset("vm", "web", "degraded", pve, loc)
	h.asset("container", "nginx", "up", web, loc)
	h.asset("server", "spare", "maintenance", "", "")
	odd := h.asset("server", "odd", "unknown", "", "")
	h.exec(`UPDATE assets SET bandwidth_capacity_mbps = 1000 WHERE id = $1`, pve)
	h.exec(`UPDATE assets SET status_changed_at = now() - interval '2 hours', status_reason = 'agent offline' WHERE id = $1`, nas)
	h.exec(`UPDATE assets SET status_changed_at = now() - interval '1 hour', status_reason = 'monitor down' WHERE id = $1`, web)

	h.agent(pve, 1)
	h.agent(nas, 3600)
	h.agent(odd, 1)
	h.exec(`UPDATE agents SET status = 'revoked' WHERE asset_id = $1`, odd)

	m1 := h.id(`INSERT INTO monitors (name, type, target, status, asset_id) VALUES ('https', 'http', 'https://example.org', 'up', $1) RETURNING id`, pve)
	h.exec(`INSERT INTO monitors (name, type, target, status) VALUES ('ping', 'icmp', '192.0.2.1', 'down'), ('new', 'icmp', '192.0.2.2', 'unknown')`)

	s24 := h.id(`INSERT INTO ip_subnets (cidr, gateway) VALUES ('10.0.0.0/24', '10.0.0.1') RETURNING id`)
	h.exec(`INSERT INTO ip_subnets (cidr) VALUES ('10.0.0.0/26'), ('192.0.2.0/31'), ('2001:db8::/64')`)
	h.exec(`INSERT INTO ip_addresses (subnet_id, address, status, asset_id) VALUES
		($1, '10.0.0.10', 'assigned', $2), ($1, '10.0.0.11', 'reserved', NULL), ($1, '10.0.0.0', 'reserved', NULL),
		(NULL, '192.0.2.0', 'assigned', $2), (NULL, '198.51.100.1', 'assigned', $2),
		(NULL, '2001:db8::1', 'assigned', $2)`, s24, pve)

	p1 := h.id(`INSERT INTO storage_pools (asset_id, name, type, total_bytes, used_bytes) VALUES ($1, 'rpool', 'zfs', 1000, 250) RETURNING id`, pve)
	h.exec(`INSERT INTO storage_pools (name, type, total_bytes, used_bytes, shared) VALUES ('san', 'san', 3000, 750, true)`)
	h.exec(`INSERT INTO storage_allocations (pool_id, asset_id, size_bytes) VALUES ($1, $2, 500), ($1, $2, 700)`, p1, web)

	t1 := h.id(`INSERT INTO backup_targets (name, type, total_bytes, used_bytes) VALUES ('pbs', 'pbs', 2000, 500) RETURNING id`)
	h.exec(`INSERT INTO backup_targets (name, type) VALUES ('s3', 's3')`)
	h.exec(`INSERT INTO backup_jobs (target_id, asset_id, name, last_status) VALUES ($1, $2, 'daily', 'failed'), ($1, $2, 'weekly', 'success')`, t1, web)

	integ := h.id(`INSERT INTO integrations (type, name) VALUES ('ddos_webhook', 'Edge shield') RETURNING id`)
	h.exec(`INSERT INTO ddos_events (integration_id, external_id, ip, asset_id, status, vector, peak_bps, started_at, details) VALUES
		($1, 'a1', '203.0.113.10', $2, 'active', 'UDP flood', 1000000000, now() - interval '10 minutes', '{"pop":"par"}'),
		($1, 'a2', '203.0.113.11', NULL, 'ended', '', NULL, now() - interval '2 hours', '{}'),
		($1, 'a3', '203.0.113.12', NULL, 'ended', '', NULL, now() - interval '3 days', '{}')`, integ, pve)
	h.exec(`UPDATE ddos_events SET ended_at = started_at + interval '5 minutes' WHERE status = 'ended'`)

	for i := range 11 {
		h.exec(`INSERT INTO status_events (asset_id, from_status, to_status, reason, occurred_at)
			VALUES ($1, 'up', 'down', 'test', now() - make_interval(mins => $2))`, nas, 10+i)
	}
	h.exec(`INSERT INTO status_events (monitor_id, from_status, to_status, reason, occurred_at)
		VALUES ($1, 'down', 'up', 'recovered', now() - interval '1 minute')`, m1)

	rx, tx, webRx := int64(300_000_000), int64(100_000_000), int64(500_000_000)
	now := time.Now()
	h.deps.Live.Set(events.LiveMetrics{AssetID: pve, TS: now, NetRxBps: &rx, NetTxBps: &tx})
	h.deps.Live.Set(events.LiveMetrics{AssetID: web, TS: now, NetRxBps: &webRx})
	return pve, nas, web
}

func TestOverview(t *testing.T) {
	h := newHarness(t)
	pve, nas, web := seedOverview(h)

	res := h.admin.Do(http.MethodGet, "/api/v1/overview", nil).Expect(t, http.StatusOK)
	raw := json.RawMessage(res.Body)
	assertExactKeys(t, "Overview", raw, "generated_at", "instance_name", "assets", "problems", "agents", "monitors",
		"bandwidth", "ipam", "storage", "backup", "ddos", "recent_events")
	assertExactKeys(t, "assets", field(t, raw, "assets"), "total", "by_kind", "by_status")
	assertExactKeys(t, "bandwidth", field(t, raw, "bandwidth"), "rx_bps", "tx_bps", "capacity_mbps", "usage_pct", "top")
	assertExactKeys(t, "ipam", field(t, raw, "ipam"), "v4_size", "v4_used", "v4_free", "utilization_pct", "subnets")
	assertExactKeys(t, "storage", field(t, raw, "storage"), "total_bytes", "used_bytes", "allocated_bytes", "usage_pct")
	assertExactKeys(t, "backup", field(t, raw, "backup"), "total_bytes", "used_bytes", "usage_pct", "targets", "failed_jobs")
	assertExactKeys(t, "ddos", field(t, raw, "ddos"), "active", "last_24h", "active_events")

	var o views.Overview
	res.JSON(t, &o)
	if o.InstanceName != "Test Lab" || time.Since(o.GeneratedAt) > time.Minute {
		t.Fatalf("header %q %v", o.InstanceName, o.GeneratedAt)
	}
	if o.Assets.Total != 6 || o.Assets.ByKind["server"] != 4 || o.Assets.ByKind["vm"] != 1 || o.Assets.ByKind["container"] != 1 ||
		o.Assets.ByStatus["up"] != 2 || o.Assets.ByStatus["down"] != 1 || o.Assets.ByStatus["degraded"] != 1 ||
		o.Assets.ByStatus["unknown"] != 1 || o.Assets.ByStatus["maintenance"] != 1 {
		t.Fatalf("assets %+v", o.Assets)
	}

	var problems []json.RawMessage
	_ = json.Unmarshal(field(t, raw, "problems"), &problems)
	assertExactKeys(t, "problem", problems[0], "id", "kind", "name", "status", "status_reason", "status_changed_at",
		"parent_name", "location_name")
	if len(o.Problems) != 2 || o.Problems[0].ID != nas || o.Problems[1].ID != web {
		t.Fatalf("problems must be longest first: %+v", o.Problems)
	}
	if p := o.Problems[0]; p.ParentName != nil || deref(p.LocationName) != "Paris DC" || p.StatusReason != "agent offline" {
		t.Fatalf("nas problem %+v", p)
	}
	if p := o.Problems[1]; deref(p.ParentName) != "pve-01" || p.Kind != "vm" || p.Status != "degraded" {
		t.Fatalf("web problem %+v", p)
	}

	if o.Agents != (views.OverviewAgents{Total: 2, Online: 1, Offline: 1}) {
		t.Fatalf("agents %+v (revoked agents excluded)", o.Agents)
	}
	if o.Monitors != (views.OverviewMonitors{Total: 3, Up: 1, Down: 1}) {
		t.Fatalf("monitors %+v", o.Monitors)
	}

	bw := o.Bandwidth
	if bw.RxBps != 300_000_000 || bw.TxBps != 100_000_000 || bw.CapacityMbps != 1000 || bw.UsagePct != 30 {
		t.Fatalf("bandwidth %+v", bw)
	}
	if len(bw.Top) != 2 || bw.Top[0].Asset.ID != web || bw.Top[1].Asset.ID != pve || bw.Top[0].Asset.Kind != "vm" {
		t.Fatalf("top %+v", bw.Top)
	}

	// The /ipam/summary rule: 10.0.0.0/26 is nested in the /24 and not
	// counted twice; the unrecorded gateway consumes one address, the row on
	// the network address none; 198.51.100.1 is outside every subnet; IPv6 is
	// not part of the v4 totals.
	if o.IPAM != (views.OverviewIPAM{V4Size: "256", V4Used: 4, V4Free: "252", UtilizationPct: 1.56, Subnets: 4}) {
		t.Fatalf("ipam %+v", o.IPAM)
	}
	if o.Storage != (views.OverviewStorage{TotalBytes: 4000, UsedBytes: 1000, AllocatedBytes: 1200, UsagePct: 25}) {
		t.Fatalf("storage %+v", o.Storage)
	}
	if o.Backup != (views.OverviewBackup{TotalBytes: 2000, UsedBytes: 500, UsagePct: 25, Targets: 2, FailedJobs: 1}) {
		t.Fatalf("backup %+v", o.Backup)
	}

	if o.DDoS.Active != 1 || o.DDoS.Last24h != 2 || len(o.DDoS.ActiveEvents) != 1 {
		t.Fatalf("ddos %+v", o.DDoS)
	}
	var attacks []json.RawMessage
	_ = json.Unmarshal(field(t, field(t, raw, "ddos"), "active_events"), &attacks)
	assertExactKeys(t, "DDoSEvent", attacks[0], "id", "integration", "external_id", "ip", "asset", "status", "vector",
		"peak_bps", "peak_pps", "started_at", "ended_at", "duration_seconds", "details")
	assertExactKeys(t, "DDoSEvent.integration", field(t, attacks[0], "integration"), "id", "name", "type")
	assertExactKeys(t, "DDoSEvent.asset", field(t, attacks[0], "asset"), "id", "kind", "name", "status")
	ev := o.DDoS.ActiveEvents[0]
	if ev.IP != "203.0.113.10" || ev.Integration.Name != "Edge shield" || ev.Integration.Type != "ddos_webhook" ||
		ev.Asset == nil || ev.Asset.ID != pve || deref(ev.PeakBps) != 1_000_000_000 || ev.PeakPps != nil || ev.EndedAt != nil ||
		ev.DurationSeconds < 595 || ev.DurationSeconds > 700 || !jsonEqual(ev.Details, `{"pop":"par"}`) {
		t.Fatalf("active attack %+v", ev)
	}
	if string(field(t, attacks[0], "peak_pps")) != "null" || string(field(t, attacks[0], "ended_at")) != "null" {
		t.Fatal("nullable DDoS fields must be null")
	}

	if len(o.RecentEvents) != 10 {
		t.Fatalf("recent events: %d", len(o.RecentEvents))
	}
	var recent []json.RawMessage
	_ = json.Unmarshal(field(t, raw, "recent_events"), &recent)
	assertExactKeys(t, "StatusEvent", recent[0], "id", "asset", "monitor", "from_status", "to_status", "reason", "occurred_at")
	first := o.RecentEvents[0]
	if first.Asset != nil || first.Monitor == nil || first.Monitor.Name != "https" || first.ToStatus != "up" {
		t.Fatalf("newest event must be the monitor recovery: %+v", first)
	}
	if string(field(t, recent[0], "asset")) != "null" {
		t.Fatal("asset of a monitor event must be null")
	}
	if second := o.RecentEvents[1]; second.Asset == nil || second.Asset.ID != nas || second.Monitor != nil {
		t.Fatalf("second event %+v", second)
	}
	for i := 1; i < len(o.RecentEvents); i++ {
		if o.RecentEvents[i].OccurredAt.After(o.RecentEvents[i-1].OccurredAt) {
			t.Fatal("recent events must be newest first")
		}
	}
}

func TestOverviewEmptyAndPermissions(t *testing.T) {
	h := newHarness(t)
	kiosk := h.tokenClient("kiosk", identity.PermOverviewRead)
	res := kiosk.Do(http.MethodGet, "/api/v1/overview", nil).Expect(t, http.StatusOK)
	raw := json.RawMessage(res.Body)
	for _, list := range []string{"problems", "recent_events"} {
		if string(field(t, raw, list)) != "[]" {
			t.Fatalf("%s must be [] on an empty instance", list)
		}
	}
	if string(field(t, field(t, raw, "bandwidth"), "top")) != "[]" ||
		string(field(t, field(t, raw, "ddos"), "active_events")) != "[]" {
		t.Fatalf("empty lists must be []: %s", raw)
	}
	assertExactKeys(t, "by_kind", field(t, field(t, raw, "assets"), "by_kind"), "server", "vm", "container")
	assertExactKeys(t, "by_status", field(t, field(t, raw, "assets"), "by_status"),
		"up", "down", "degraded", "unknown", "maintenance", "monitoring_off")
	if string(field(t, field(t, raw, "ipam"), "v4_size")) != `"0"` {
		t.Fatal("v4_size must be a decimal string")
	}

	h.viewer().Do(http.MethodGet, "/api/v1/overview", nil).Expect(t, http.StatusOK)
	h.tokenClient("api", identity.PermAssetsRead).Do(http.MethodGet, "/api/v1/overview", nil).Expect(t, http.StatusForbidden)
}

// TestOverviewSpeed checks the overview stays fast on 1000 assets (target
// < 50 ms; the assertion is generous to avoid flakiness on slow CI).
func TestOverviewSpeed(t *testing.T) {
	h := newHarness(t)
	h.exec(`INSERT INTO assets (kind, name, status, status_changed_at, bandwidth_capacity_mbps)
		SELECT 'server', 'srv-' || g, CASE WHEN g % 10 = 0 THEN 'down' ELSE 'up' END, now() - make_interval(secs => g), 1000
		FROM generate_series(1, 1000) g`)
	h.exec(`INSERT INTO agents (asset_id, token_prefix, token_hash, last_seen_at)
		SELECT id, 'ida_x', decode(md5(id::text), 'hex'), now() FROM assets`)
	rows, err := h.pool.Query(t.Context(), `SELECT id FROM assets`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for i, id := range ids {
		v := int64(i * 1000)
		h.deps.Live.Set(events.LiveMetrics{AssetID: id, TS: time.Now(), NetRxBps: &v, NetTxBps: &v})
	}
	h.admin.Do(http.MethodGet, "/api/v1/overview", nil).Expect(t, http.StatusOK) // warm-up
	start := time.Now()
	const runs = 5
	for range runs {
		h.admin.Do(http.MethodGet, "/api/v1/overview", nil).Expect(t, http.StatusOK)
	}
	avg := time.Since(start) / runs
	t.Logf("overview on 1000 assets: %s per request", avg)
	if avg > 500*time.Millisecond {
		t.Fatalf("overview too slow: %s", avg)
	}
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// The overview counts the owned ranges of a subnet like the IPAM page: the
// space outside them is not ours and is neither usable nor used, whatever
// discovery recorded there.
func TestOverviewIPAMRanges(t *testing.T) {
	h := newHarness(t)
	sub := h.id(`INSERT INTO ip_subnets (cidr) VALUES ('10.9.0.0/24') RETURNING id`)
	h.exec(`INSERT INTO ip_subnet_ranges (subnet_id, first, last) VALUES ($1, '10.9.0.10', '10.9.0.19')`, sub)
	h.exec(`INSERT INTO ip_addresses (address, status) VALUES ('10.9.0.10', 'assigned'), ('10.9.0.200', 'assigned')`)

	var o views.Overview
	h.admin.Do(http.MethodGet, "/api/v1/overview", nil).Expect(t, http.StatusOK).JSON(t, &o)
	want := views.OverviewIPAM{V4Size: "10", V4Used: 1, V4Free: "9", UtilizationPct: 10, Subnets: 1}
	if o.IPAM != want {
		t.Fatalf("ipam %+v, want %+v", o.IPAM, want)
	}
}
