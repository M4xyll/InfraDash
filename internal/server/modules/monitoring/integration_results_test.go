package monitoring

import (
	"context"
	"net/http"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/events"
)

func TestCheckNowAndTransitions(t *testing.T) {
	h := newHarness(t)
	srv := h.insertAsset("server", "srv", nil, "")
	mon := h.createMonitor(map[string]any{"name": "api", "type": "http", "target": "https://api.example.com",
		"failure_threshold": 2, "asset_id": srv})
	sub := h.subscribe(events.MonitorStatusChanged)

	// manual check → result returned, unknown → up transition
	res := h.admin.Do(http.MethodPost, "/api/v1/monitors/"+mon.ID+"/check", nil).Expect(t, http.StatusOK)
	assertExactKeys(t, "result", res.Body, "ts", "ok", "latency_ms", "error")
	var r MonitorResult
	res.JSON(t, &r)
	if !r.OK || r.LatencyMS == nil || *r.LatencyMS != 12.5 {
		t.Fatalf("result %+v", r)
	}
	// rate limited: 1 per 5 s per monitor, with Retry-After
	again := h.admin.Do(http.MethodPost, "/api/v1/monitors/"+mon.ID+"/check", nil).Expect(t, http.StatusTooManyRequests)
	if ra := again.Header.Get("Retry-After"); ra == "" || ra == "60" {
		t.Fatalf("Retry-After %q", ra)
	}
	if again.ErrorCode() != "rate_limited" {
		t.Fatalf("code %s", again.ErrorCode())
	}
	if authtest.CountAudit(t, h.pool, "monitor.check", true) != 1 {
		t.Fatal("monitor.check not audited")
	}

	var got Monitor
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID, nil).Expect(t, http.StatusOK).JSON(t, &got)
	if got.Status != statusUp || got.LastCheckedAt == nil || got.LastLatencyMS == nil || *got.LastLatencyMS != 12.5 ||
		got.StatusChangedAt == nil || got.Uptime24h == nil || *got.Uptime24h != 100 {
		t.Fatalf("after check %+v", got)
	}

	// scheduled checks: down only after failure_threshold consecutive failures
	fc := h.checker(typeHTTP)
	fc.push(checkOutcome{Error: "connection refused"}, checkOutcome{Error: "connection refused"})
	ctx := context.Background()
	h.mod.scheduledCheck(ctx, mon.ID)
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID, nil).JSON(t, &got)
	if got.Status != statusUp || got.ConsecutiveFailures != 1 || got.LastError != "connection refused" {
		t.Fatalf("after 1 failure %+v", got)
	}
	h.mod.scheduledCheck(ctx, mon.ID)
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID, nil).JSON(t, &got)
	if got.Status != statusDown || got.ConsecutiveFailures != 2 || *got.Uptime24h != round3(100.0/3) {
		t.Fatalf("after 2 failures %+v", got)
	}
	h.mod.scheduledCheck(ctx, mon.ID) // success
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID, nil).JSON(t, &got)
	if got.Status != statusUp || got.ConsecutiveFailures != 0 || got.LastError != "" {
		t.Fatalf("after recovery %+v", got)
	}

	evs := drain(sub)
	if len(evs) != 3 {
		t.Fatalf("%d monitor events, want 3 (unknown→up, up→down, down→up)", len(evs))
	}
	down := evs[1].Data.(events.MonitorStatusChangedData)
	if down.From != statusUp || down.To != statusDown || down.Error != "connection refused" || down.AssetID == nil || *down.AssetID != srv {
		t.Fatalf("down event %+v", down)
	}
	var reasons []string
	rows, err := h.pool.Query(ctx, `SELECT reason FROM status_events WHERE monitor_id = $1 ORDER BY id`, mon.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		reasons = append(reasons, s)
	}
	rows.Close()
	if len(reasons) != 3 || reasons[1] != "2 consecutive failures: connection refused" {
		t.Fatalf("reasons %q", reasons)
	}

	// disabled monitors are skipped by the scheduler
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+mon.ID, map[string]any{"enabled": false}).Expect(t, http.StatusOK)
	var before int
	h.scalar(&before, `SELECT count(*) FROM monitor_results WHERE monitor_id = $1`, mon.ID)
	h.mod.scheduledCheck(ctx, mon.ID)
	var after int
	h.scalar(&after, `SELECT count(*) FROM monitor_results WHERE monitor_id = $1`, mon.ID)
	if after != before {
		t.Fatal("a disabled monitor was checked by the scheduler")
	}
	h.mod.scheduledCheck(ctx, "6f1c3a52-9d0b-4c33-8a8e-0f3a3c1e2b4d") // deleted monitor: silently ignored

	h.admin.Do(http.MethodPost, "/api/v1/monitors/6f1c3a52-9d0b-4c33-8a8e-0f3a3c1e2b4d/check", nil).Expect(t, http.StatusNotFound)
}

func round3(v float64) float64 { return *roundPtr(&v, 3) }

func TestResultsAndUptime(t *testing.T) {
	h := newHarness(t)
	mon := h.createMonitor(map[string]any{"name": "m", "type": "icmp", "target": "10.0.0.1"})
	other := h.createMonitor(map[string]any{"name": "other", "type": "icmp", "target": "10.0.0.2"})

	// no data: nulls, empty points
	res := h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID+"/results", nil).Expect(t, http.StatusOK)
	assertExactKeys(t, "results", res.Body, "points", "uptime_pct", "avg_latency_ms")
	if string(res.Body) != `{"points":[],"uptime_pct":null,"avg_latency_ms":null}`+"\n" {
		t.Fatalf("empty results %s", res.Body)
	}

	// 3000 results over the last 24 h (one every 28.8 s), every 10th failing,
	// plus 2 results 3 days ago (7-day uptime only) and an old one.
	h.exec(`INSERT INTO monitor_results (monitor_id, ts, ok, latency_ms, error)
		SELECT $1, now() - (g * interval '28.8 seconds') - interval '1 second', g % 10 <> 0,
		       CASE WHEN g % 10 <> 0 THEN 10 END, CASE WHEN g % 10 = 0 THEN 'timeout' ELSE '' END
		FROM generate_series(0, 2999) g`, mon.ID)
	h.exec(`INSERT INTO monitor_results (monitor_id, ts, ok) VALUES
		($1, now() - interval '3 days', false), ($1, now() - interval '3 days 1 minute', false),
		($1, now() - interval '40 days', true)`, mon.ID)
	h.exec(`INSERT INTO monitor_results (monitor_id, ts, ok) VALUES ($1, now() - interval '1 hour', true)`, other.ID)

	var out ResultsResponse
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID+"/results?range=24h", nil).Expect(t, http.StatusOK).JSON(t, &out)
	if len(out.Points) == 0 || len(out.Points) > maxPoints {
		t.Fatalf("%d points", len(out.Points))
	}
	if out.UptimePct == nil || *out.UptimePct != 90 || out.AvgLatencyMS == nil || *out.AvgLatencyMS != 10 {
		t.Fatalf("aggregates %+v %+v", out.UptimePct, out.AvgLatencyMS)
	}
	failing := 0
	for i, p := range out.Points {
		if i > 0 && !p.TS.After(out.Points[i-1].TS) {
			t.Fatal("points must be in chronological order")
		}
		if !p.OK {
			failing++
			if p.Error != "timeout" {
				t.Fatalf("failing bucket without error %+v", p)
			}
		}
	}
	// bucket = 120 s holds ~4 results: any failure marks the bucket not ok
	if failing < 250 {
		t.Fatalf("only %d failing buckets: ok must mean all ok in the bucket", failing)
	}

	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID+"/results?range=1h", nil).Expect(t, http.StatusOK).JSON(t, &out)
	if len(out.Points) != 125 { // 3600 s / 28.8 s
		t.Fatalf("1h: %d points, want 125 (no downsampling needed)", len(out.Points))
	}
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID+"/results?range=30d", nil).Expect(t, http.StatusOK).JSON(t, &out)
	if len(out.Points) > maxPoints || *out.UptimePct != round3(100*2700.0/3002) {
		t.Fatalf("30d: %d points, uptime %v", len(out.Points), *out.UptimePct)
	}
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID+"/results?range=2d", nil).Expect(t, http.StatusUnprocessableEntity)

	// uptime_24h / uptime_7d for the whole page in one query
	var list struct{ Items []Monitor }
	h.admin.Do(http.MethodGet, "/api/v1/monitors", nil).Expect(t, http.StatusOK).JSON(t, &list)
	byName := map[string]Monitor{}
	for _, m := range list.Items {
		byName[m.Name] = m
	}
	m := byName["m"]
	if m.Uptime24h == nil || *m.Uptime24h != 90 || m.Uptime7d == nil || *m.Uptime7d != round3(100*2700.0/3002) {
		t.Fatalf("uptime %v %v", m.Uptime24h, m.Uptime7d)
	}
	if o := byName["other"]; o.Uptime24h == nil || *o.Uptime24h != 100 {
		t.Fatalf("other uptime %v", o.Uptime24h)
	}

	// retention: results older than monitoring.results_retention_days (30)
	n, err := h.mod.purgeResults(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("purged %d, %v", n, err)
	}
	if err := h.deps.Settings.Set(context.Background(), "monitoring.results_retention_days", int64(1)); err != nil {
		t.Fatal(err)
	}
	if n, _ := h.mod.purgeResults(context.Background()); n != 2 {
		t.Fatalf("purged %d with 1 day retention, want 2", n)
	}
}
