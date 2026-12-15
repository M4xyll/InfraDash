package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

var testAt = time.Date(2026, 3, 1, 12, 34, 56, 0, time.UTC)

func ev(typ string, data any) events.Event { return events.Event{Type: typ, Data: data, At: testAt} }

func TestTranslateAssetTransitions(t *testing.T) {
	cases := []struct {
		from, to string
		want     string // "" = no notification
	}{
		{"up", "down", EventAssetDown},
		{"unknown", "down", EventAssetDown},
		{"maintenance", "down", EventAssetDown},
		{"up", "degraded", EventAssetDegraded},
		{"down", "up", EventAssetUp},
		{"degraded", "up", EventAssetUp},
		{"unknown", "up", ""},
		{"maintenance", "up", ""},
		{"up", "maintenance", ""},
		{"down", "unknown", ""},
	}
	for _, c := range cases {
		d := events.AssetStatusChangedData{AssetID: "a1", Kind: "server", Name: "web-01", From: c.from, To: c.to, Reason: "agent offline"}
		msg, ok := translate(context.Background(), ev(events.AssetStatusChanged, d), nil)
		if c.want == "" {
			if ok {
				t.Errorf("%s→%s must not notify, got %s", c.from, c.to, msg.Event)
			}
			continue
		}
		if !ok || msg.Event != c.want {
			t.Errorf("%s→%s: got %v, want %s", c.from, c.to, msg, c.want)
			continue
		}
		if msg.Subject != "asset:a1" || msg.Link != "/assets/a1" || !msg.At.Equal(testAt) {
			t.Errorf("subject/link/at: %+v", msg)
		}
	}
	msg, _ := translate(context.Background(), ev(events.AssetStatusChanged,
		&events.AssetStatusChangedData{AssetID: "a1", Name: "web-01", From: "up", To: "down", Reason: "agent offline"}), nil)
	if got := msg.Headline(); got != "🔴 web-01 is DOWN — agent offline" {
		t.Fatalf("headline %q", got)
	}
}

func TestTranslateMonitorAndAgent(t *testing.T) {
	m, ok := translate(context.Background(), ev(events.MonitorStatusChanged,
		events.MonitorStatusChangedData{MonitorID: "m1", Name: "HTTPS web-01", From: "up", To: "down", Error: "HTTP 502"}), nil)
	if !ok || m.Event != EventMonitorDown || m.Headline() != "🔴 Monitor HTTPS web-01 is DOWN — HTTP 502" || m.Link != "/monitoring/m1" {
		t.Fatalf("monitor down: %+v", m)
	}
	if _, ok := translate(context.Background(), ev(events.MonitorStatusChanged,
		events.MonitorStatusChangedData{MonitorID: "m1", From: "unknown", To: "up"}), nil); ok {
		t.Fatal("first check up must not notify")
	}
	if m, ok := translate(context.Background(), ev(events.MonitorStatusChanged,
		events.MonitorStatusChangedData{MonitorID: "m1", Name: "x", From: "down", To: "up"}), nil); !ok || m.Event != EventMonitorUp {
		t.Fatal("down→up must notify monitor.up")
	}

	lookup := func(_ context.Context, id string) (string, string, error) {
		if id == "a1" {
			return "web-01", "vm", nil
		}
		return "", "", errors.New("no rows")
	}
	m, ok = translate(context.Background(), ev(events.AgentConnectionChanged,
		events.AgentConnectionChangedData{AgentID: "g1", AssetID: "a1", Online: false}), lookup)
	if !ok || m.Event != EventAgentOffline || m.Title != "Agent on web-01 is OFFLINE" || m.Fields[0].Name != "VM" {
		t.Fatalf("agent offline: %+v", m)
	}
	if d := m.Data.(agentData); d.AssetName != "web-01" || d.Online {
		t.Fatalf("agent data %+v", d)
	}
	m, ok = translate(context.Background(), ev(events.AgentConnectionChanged,
		map[string]any{"agent_id": "g2", "asset_id": "deadbeef-0000", "online": true}), lookup)
	if !ok || m.Event != EventAgentOnline || m.Title != "Agent on asset deadbeef is ONLINE" {
		t.Fatalf("agent online from map payload, unknown asset: %+v", m)
	}
}

func TestTranslateDDoS(t *testing.T) {
	// Shape published by the integrations module (docs/api.md §8 DDoSEvent).
	type ref struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type,omitempty"`
	}
	type ddosEvent struct {
		ID          string     `json:"id"`
		Integration ref        `json:"integration"`
		IP          string     `json:"ip"`
		Asset       *ref       `json:"asset"`
		Status      string     `json:"status"`
		Vector      string     `json:"vector"`
		PeakBps     *int64     `json:"peak_bps"`
		PeakPps     *int64     `json:"peak_pps"`
		StartedAt   time.Time  `json:"started_at"`
		EndedAt     *time.Time `json:"ended_at"`
	}
	bps, pps := int64(1_234_000_000), int64(150_000)
	end := testAt.Add(12 * time.Minute)
	e := ddosEvent{ID: "d1", Integration: ref{ID: "i1", Name: "OVH", Type: "ddos_ovh"}, IP: "203.0.113.5",
		Asset: &ref{ID: "a1", Name: "web-01"}, Status: "active", Vector: "UDP flood", PeakBps: &bps, PeakPps: &pps, StartedAt: testAt}

	m, ok := translate(context.Background(), ev(events.DDoSEventStarted, e), nil)
	if !ok || m.Event != EventDDoSStarted {
		t.Fatalf("started: %v", ok)
	}
	if got := m.Headline(); got != "🚨 DDoS attack on 203.0.113.5 (web-01) — UDP flood, peak 1.2 Gbps / 150 kpps" {
		t.Fatalf("headline %q", got)
	}
	if m.Subject != "ddos:d1" || m.Link != "/ddos" {
		t.Fatalf("subject/link %q %q", m.Subject, m.Link)
	}
	// The webhook data is the published object, untouched.
	var back ddosEvent
	if err := json.Unmarshal(m.Data.(json.RawMessage), &back); err != nil || back.Integration.Type != "ddos_ovh" {
		t.Fatalf("data %s %v", m.Data, err)
	}

	e.Status, e.EndedAt = "ended", &end
	m, ok = translate(context.Background(), ev(events.DDoSEventEnded, &e), nil)
	if !ok || m.Headline() != "🟢 DDoS attack on 203.0.113.5 (web-01) ended — lasted 12 min, peak 1.2 Gbps / 150 kpps" {
		t.Fatalf("ended headline %q", m.Headline())
	}
	if _, ok := translate(context.Background(), ev(events.DDoSEventStarted, map[string]any{"id": "x"}), nil); ok {
		t.Fatal("payload without ip must be ignored")
	}
	if _, ok := translate(context.Background(), ev(events.DDoSEventUpdated, e), nil); ok {
		t.Fatal("updates do not notify")
	}
}

func TestTranslateStorageAndBackup(t *testing.T) {
	m, ok := translate(context.Background(), ev(events.StorageThreshold,
		events.StorageThresholdData{PoolID: "p1", Name: "tank", Kind: "pool", UsagePct: 91.46}), nil)
	if !ok || m.Headline() != "🟠 Storage pool tank is 91.5% full" || m.Link != "/storage/pools/p1" {
		t.Fatalf("storage: %q %q", m.Headline(), m.Link)
	}
	m, _ = translate(context.Background(), ev(events.StorageThreshold,
		events.StorageThresholdData{PoolID: "t1", Name: "nas", Kind: "backup_target", UsagePct: 97}), nil)
	if m.Headline() != "🔴 Backup target nas is 97% full" || m.Link != "/backups" || m.Severity != sevCritical {
		t.Fatalf("backup target: %q", m.Headline())
	}
	m, ok = translate(context.Background(), ev(events.BackupFailed,
		events.BackupFailedData{JobID: "j1", Name: "nightly-db", TargetName: "nas", AssetName: "db-01", Message: "exit code 2"}), nil)
	if !ok || m.Headline() != "🔴 Backup nightly-db FAILED — exit code 2" || len(m.Fields) != 3 {
		t.Fatalf("backup: %q %v", m.Headline(), m.Fields)
	}
	if _, ok := translate(context.Background(), ev(events.AssetCreated, nil), nil); ok {
		t.Fatal("unrelated events are ignored")
	}
	if _, ok := translate(context.Background(), ev(events.BackupFailed, "garbage"), nil); ok {
		t.Fatal("malformed payloads are ignored")
	}
}

func TestHumanize(t *testing.T) {
	cases := map[string]string{
		formatRate(950, "bps"):            "950 bps",
		formatRate(1_234_000_000, "bps"):  "1.2 Gbps",
		formatRate(10_000_000, "bps"):     "10 Mbps",
		formatRate(150_000, "pps"):        "150 kpps",
		formatRate(2_500_000, "pps"):      "2.5 Mpps",
		formatDuration(45 * time.Second):  "45 s",
		formatDuration(12 * time.Minute):  "12 min",
		formatDuration(125 * time.Minute): "2 h 5 min",
		formatDuration(76 * time.Hour):    "3 d 4 h",
		formatPercent(91):                 "91%",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
