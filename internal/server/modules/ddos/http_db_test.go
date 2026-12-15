package ddos

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/auth/authtest"
)

type listResponse struct {
	Items  []json.RawMessage `json:"items"`
	Total  int               `json:"total"`
	Limit  int               `json:"limit"`
	Offset int               `json:"offset"`
}

var eventKeys = []string{"id", "integration", "external_id", "ip", "asset", "status", "vector", "peak_bps",
	"peak_pps", "started_at", "ended_at", "duration_seconds", "details"}

// seedEvents creates two integrations and three events.
func seedEvents(t *testing.T, e *env) (hook, poll, srv string) {
	t.Helper()
	srv = e.server("edge-1")
	e.ipAddress("203.0.113.7", srv)
	hook = e.integration(TypeWebhook, "Hook", true, map[string]any{}, nil)
	poll = e.integration(TypeGenericHTTP, "Poller", true, map[string]any{"url": "https://x.test"}, nil)
	e.exec(`INSERT INTO integrations (type, name) VALUES ('proxmox', 'PVE')`) // not a provider
	now := time.Now().UTC()
	e.apply(hook, Batch{
		Events: []Observation{
			{ExternalID: "old", IP: "203.0.113.7", Active: false, PeakBps: i64(5000), StartedAt: now.Add(-48 * time.Hour), EndedAt: now.Add(-47 * time.Hour)},
			{ExternalID: "new", IP: "203.0.113.7", Active: true, Vector: "SYN", StartedAt: now.Add(-10 * time.Minute)},
		},
		Protected: []ProtectedObservation{{IP: "203.0.113.7", Mitigation: MitigationUnknown, UnderAttack: true}},
	})
	e.apply(poll, Batch{
		Events:    []Observation{{ExternalID: "p1", IP: "198.51.100.1", Active: true, PeakBps: i64(100), StartedAt: now.Add(-time.Hour)}},
		Protected: []ProtectedObservation{{IP: "198.51.100.0/24", Mitigation: MitigationAuto}},
	})
	e.bus.take(t, 3)
	return hook, poll, srv
}

func TestEventsEndpoints(t *testing.T) {
	e := newEnv(t)
	admin, _ := authtest.Bootstrap(t, e.api, e.svc)
	hook, poll, srv := seedEvents(t, e)

	var list listResponse
	admin.Do(http.MethodGet, "/api/v1/ddos/events", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 3 || len(list.Items) != 3 || list.Limit != 50 || list.Offset != 0 {
		t.Fatalf("list = %+v", list)
	}
	var first, last DDoSEvent
	requireKeys(t, list.Items[0], eventKeys...)
	_ = json.Unmarshal(list.Items[0], &first)
	_ = json.Unmarshal(list.Items[2], &last)
	if first.ExternalID != "new" || last.ExternalID != "old" {
		t.Fatalf("order: first %s last %s", first.ExternalID, last.ExternalID)
	}
	if first.Asset == nil || first.Asset.ID != srv || first.Integration.Name != "Hook" || first.Integration.Type != TypeWebhook ||
		first.EndedAt != nil || first.DurationSeconds < 590 || first.Details == nil {
		t.Fatalf("first = %+v", first)
	}
	// Nullable fields are present as null.
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(list.Items[0], &raw)
	if string(raw["ended_at"]) != "null" || string(raw["peak_bps"]) != "null" || string(raw["details"]) != "{}" {
		t.Fatalf("nullable encoding: %s", list.Items[0])
	}
	_ = json.Unmarshal(list.Items[1], &raw)
	if string(raw["asset"]) != "null" {
		t.Fatalf("asset not null: %s", list.Items[1])
	}

	filters := map[string]int{
		"status=active":  2,
		"status=ended":   1,
		"ip=203.0.113.7": 2,
		"ip=" + url.QueryEscape("198.51.100.0/24"):  1,
		"asset_id=" + srv:                           2,
		"integration_id=" + poll:                    1,
		"integration_id=" + hook + "&status=active": 1,
		"from=" + ts(time.Now().Add(-2*time.Hour)):  2, // overlaps: both active ones
		"to=" + ts(time.Now().Add(-30*time.Minute)): 2, // started before: old + p1
		"limit=1&offset=1":                          3,
	}
	for q, want := range filters {
		var l listResponse
		admin.Do(http.MethodGet, "/api/v1/ddos/events?"+q, nil).Expect(t, http.StatusOK).JSON(t, &l)
		if l.Total != want {
			t.Errorf("%s: total = %d, want %d", q, l.Total, want)
		}
	}
	for _, q := range []string{"status=over", "ip=nope", "asset_id=1", "from=yesterday", "limit=0",
		"from=" + ts(time.Now()) + "&to=" + ts(time.Now().Add(-time.Hour))} {
		res := admin.Do(http.MethodGet, "/api/v1/ddos/events?"+q, nil)
		if res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422", q, res.Status)
		}
	}

	var got DDoSEvent
	admin.Do(http.MethodGet, "/api/v1/ddos/events/"+first.ID, nil).Expect(t, http.StatusOK).JSON(t, &got)
	if got.ID != first.ID || got.Vector != "SYN" {
		t.Fatalf("get = %+v", got)
	}
	admin.Do(http.MethodGet, "/api/v1/ddos/events/00000000-0000-4000-8000-000000000000", nil).Expect(t, http.StatusNotFound)
	admin.Do(http.MethodGet, "/api/v1/ddos/events/not-a-uuid", nil).Expect(t, http.StatusNotFound)
}

func TestProtectedIPsEndpoint(t *testing.T) {
	e := newEnv(t)
	admin, _ := authtest.Bootstrap(t, e.api, e.svc)
	_, poll, srv := seedEvents(t, e)

	var list listResponse
	admin.Do(http.MethodGet, "/api/v1/ddos/ips", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 2 {
		t.Fatalf("list = %+v", list)
	}
	requireKeys(t, list.Items[0], "integration", "ip", "asset", "mitigation", "under_attack", "updated_at")
	requireKeys(t, mustField(t, list.Items[0], "integration"), "id", "name")
	var ips []ProtectedIP
	for _, it := range list.Items {
		var p ProtectedIP
		_ = json.Unmarshal(it, &p)
		ips = append(ips, p)
	}
	// Attacked first; the block contains the active attack 198.51.100.1.
	if ips[0].IP != "198.51.100.0/24" || !ips[0].UnderAttack || ips[0].Mitigation != MitigationAuto || ips[0].Asset != nil {
		t.Fatalf("ips[0] = %+v", ips[0])
	}
	if ips[1].IP != "203.0.113.7" || ips[1].Asset == nil || ips[1].Asset.ID != srv || ips[1].Integration.Name != "Hook" {
		t.Fatalf("ips[1] = %+v", ips[1])
	}
	var l listResponse
	admin.Do(http.MethodGet, "/api/v1/ddos/ips?integration_id="+poll, nil).Expect(t, http.StatusOK).JSON(t, &l)
	if l.Total != 1 {
		t.Fatalf("integration filter: %d", l.Total)
	}
	admin.Do(http.MethodGet, "/api/v1/ddos/ips?under_attack=false", nil).Expect(t, http.StatusOK).JSON(t, &l)
	if l.Total != 0 || l.Items == nil {
		t.Fatalf("under_attack filter: %+v", l)
	}
	admin.Do(http.MethodGet, "/api/v1/ddos/ips?under_attack=maybe", nil).Expect(t, http.StatusUnprocessableEntity)
}

func TestSummaryEndpoint(t *testing.T) {
	e := newEnv(t)
	admin, _ := authtest.Bootstrap(t, e.api, e.svc)

	// Empty instance: zero values, null optionals, 30 zero-filled days.
	res := admin.Do(http.MethodGet, "/api/v1/ddos/summary", nil).Expect(t, http.StatusOK)
	requireKeys(t, res.Body, "active_attacks", "attacks_24h", "attacks_30d", "protected_ips", "ips_under_attack",
		"max_peak_bps_30d", "last_attack", "providers", "timeline")
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(res.Body, &raw)
	if string(raw["last_attack"]) != "null" || string(raw["max_peak_bps_30d"]) != "null" || string(raw["providers"]) != "[]" {
		t.Fatalf("empty summary: %s", res.Body)
	}

	seedEvents(t, e)
	var s Summary
	admin.Do(http.MethodGet, "/api/v1/ddos/summary", nil).Expect(t, http.StatusOK).JSON(t, &s)
	if s.ActiveAttacks != 2 || s.Attacks24h != 2 || s.Attacks30d != 3 || s.ProtectedIPs != 2 || s.IPsUnderAttack != 2 ||
		s.MaxPeakBps30d == nil || *s.MaxPeakBps30d != 5000 || s.LastAttack == nil || s.LastAttack.ExternalID != "new" {
		t.Fatalf("summary = %+v", s)
	}
	if len(s.Providers) != 2 || s.Providers[0].Name != "Hook" || s.Providers[1].Type != TypeGenericHTTP || s.Providers[0].LastSyncAt != nil {
		t.Fatalf("providers = %+v", s.Providers)
	}
	if len(s.Timeline) != 30 || s.Timeline[29].Day != time.Now().UTC().Format(time.DateOnly) {
		t.Fatalf("timeline = %+v", s.Timeline)
	}
	total := 0
	for _, d := range s.Timeline {
		total += d.Attacks
	}
	if total != 3 {
		t.Fatalf("timeline total = %d", total)
	}
}

func TestReadPermissions(t *testing.T) {
	e := newEnv(t)
	_, me := authtest.Bootstrap(t, e.api, e.svc)
	noDDoS := authtest.NewClient(t, e.api)
	noDDoS.Bearer = authtest.InsertAPIToken(t, e.pool, me.User.ID, "api", []string{"assets:read"})
	reader := authtest.NewClient(t, e.api)
	reader.Bearer = authtest.InsertAPIToken(t, e.pool, me.User.ID, "api", []string{"ddos:read"})
	anon := authtest.NewClient(t, e.api)
	for _, path := range []string{"/api/v1/ddos/summary", "/api/v1/ddos/events", "/api/v1/ddos/ips",
		"/api/v1/ddos/events/00000000-0000-4000-8000-000000000000"} {
		noDDoS.Do(http.MethodGet, path, nil).Expect(t, http.StatusForbidden)
		anon.Do(http.MethodGet, path, nil).Expect(t, http.StatusUnauthorized)
		if res := reader.Do(http.MethodGet, path, nil); res.Status != http.StatusOK && res.Status != http.StatusNotFound {
			t.Fatalf("%s with ddos:read: %d", path, res.Status)
		}
	}
	// No write routes exist under /ddos.
	reader.Do(http.MethodPost, "/api/v1/ddos/events", map[string]any{}).Expect(t, http.StatusMethodNotAllowed)
}

func ts(t time.Time) string { return url.QueryEscape(t.UTC().Format(time.RFC3339)) }

func mustField(t *testing.T, raw json.RawMessage, key string) json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m[key]
}
