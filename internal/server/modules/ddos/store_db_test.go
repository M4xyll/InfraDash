package ddos

import (
	"reflect"
	"testing"
	"time"
)

func TestStoreLifecycle(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	e.mod.now = func() time.Time { return now }
	srv := e.server("edge-1")
	e.ipAddress("203.0.113.7", srv)
	integ := e.integration(TypeWebhook, "hook", true, map[string]any{}, nil)

	start := now.Add(-5 * time.Minute)
	res := e.apply(integ, Batch{Events: []Observation{{ExternalID: "a", IP: "203.0.113.7", Active: true, Vector: "UDP", PeakBps: i64(100), StartedAt: start}}})
	if res.Started != 1 || res.Accepted != 1 {
		t.Fatalf("result = %+v", res)
	}
	row := e.event(integ, "a")
	if row.Status != StatusActive || row.AssetID == nil || *row.AssetID != srv || !row.StartedAt.Equal(start) || row.EndedAt != nil {
		t.Fatalf("row = %+v", row)
	}
	if got := e.bus.take(t, 1); !reflect.DeepEqual(got, []string{"ddos.event_started:a"}) {
		t.Fatalf("events = %v", got)
	}

	// Same report: nothing published.
	e.apply(integ, Batch{Events: []Observation{{ExternalID: "a", IP: "203.0.113.7", Active: true, PeakBps: i64(50)}}})
	if got := e.bus.take(t, 0); len(got) != 0 {
		t.Fatalf("unexpected events %v", got)
	}
	// Higher peak: update.
	now = now.Add(time.Minute)
	e.apply(integ, Batch{Events: []Observation{{ExternalID: "a", IP: "203.0.113.7", Active: true, PeakBps: i64(900), PeakPps: i64(5)}}})
	if got := e.bus.take(t, 1); !reflect.DeepEqual(got, []string{"ddos.event_updated:a"}) {
		t.Fatalf("events = %v", got)
	}
	if row := e.event(integ, "a"); *row.PeakBps != 900 || *row.PeakPps != 5 || row.Vector != "UDP" {
		t.Fatalf("row = %+v", row)
	}
	// Ended.
	now = now.Add(time.Minute)
	e.apply(integ, Batch{Events: []Observation{{ExternalID: "a", IP: "203.0.113.7", Active: false}}})
	if got := e.bus.take(t, 1); !reflect.DeepEqual(got, []string{"ddos.event_ended:a"}) {
		t.Fatalf("events = %v", got)
	}
	row = e.event(integ, "a")
	if row.Status != StatusEnded || row.EndedAt == nil || !row.EndedAt.Equal(now) {
		t.Fatalf("row = %+v", row)
	}
	// Published data is the API shape.
	ev, err := getEvent(t.Context(), e.pool, row.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if ev.DurationSeconds != 7*60 || ev.Asset == nil || ev.Asset.Name != "edge-1" || ev.Integration.Type != TypeWebhook {
		t.Fatalf("api event = %+v", ev)
	}
}

func TestStoreEndMissingOnlyForPolling(t *testing.T) {
	e := newEnv(t)
	integ := e.integration(TypeGenericHTTP, "poll", true, map[string]any{}, nil)
	both := []Observation{
		{ExternalID: "a", IP: "192.0.2.1", Active: true},
		{ExternalID: "b", IP: "192.0.2.2", Active: true},
	}
	e.apply(integ, Batch{Events: both, EndMissing: true})
	e.bus.take(t, 2)

	// Without EndMissing (webhook semantics) absence ends nothing.
	e.apply(integ, Batch{Events: both[:1]})
	if row := e.event(integ, "b"); row.Status != StatusActive {
		t.Fatalf("b ended without EndMissing: %+v", row)
	}
	// A malformed report of "b" must not end it either.
	res := e.apply(integ, Batch{Events: []Observation{both[0], {ExternalID: "b", IP: "garbage", Active: true}}, EndMissing: true})
	if res.Rejected != 1 || e.event(integ, "b").Status != StatusActive {
		t.Fatalf("malformed report ended b: %+v", res)
	}
	// Polling without "b": ended.
	res = e.apply(integ, Batch{Events: both[:1], EndMissing: true})
	if res.Ended != 1 || e.event(integ, "b").Status != StatusEnded || e.event(integ, "a").Status != StatusActive {
		t.Fatalf("result = %+v", res)
	}
	if got := e.bus.take(t, 1); !reflect.DeepEqual(got, []string{"ddos.event_ended:b"}) {
		t.Fatalf("events = %v", got)
	}
	// Polling providers are the source of truth: "b" listed again reopens it.
	e.apply(integ, Batch{Events: both, EndMissing: true})
	if row := e.event(integ, "b"); row.Status != StatusActive || row.EndedAt != nil {
		t.Fatalf("b not reopened: %+v", row)
	}
	if got := e.bus.take(t, 1); !reflect.DeepEqual(got, []string{"ddos.event_updated:b"}) {
		t.Fatalf("events = %v", got)
	}
	e.apply(integ, Batch{Events: both[:1], EndMissing: true})
	e.bus.take(t, 1)
	// Other integrations are untouched.
	other := e.integration(TypeGenericHTTP, "other", true, map[string]any{}, nil)
	e.apply(other, Batch{Events: []Observation{{ExternalID: "z", IP: "192.0.2.9", Active: true}}})
	e.apply(integ, Batch{EndMissing: true})
	if e.event(other, "z").Status != StatusActive || e.event(integ, "a").Status != StatusEnded {
		t.Fatal("EndMissing crossed integrations or did not end a")
	}
}

func TestStoreAssetResolution(t *testing.T) {
	e := newEnv(t)
	direct, routedWide, routedNarrow := e.server("direct"), e.server("wide"), e.server("narrow")
	e.subnet("198.51.100.0/24", routedWide)
	e.subnet("198.51.100.0/28", routedNarrow)
	e.subnet("203.0.113.0/24", "")
	e.ipAddress("203.0.113.7", direct)
	e.exec(`INSERT INTO ip_addresses (address, status) VALUES ('203.0.113.8', 'reserved')`)
	integ := e.integration(TypeWebhook, "hook", true, map[string]any{}, nil)

	e.apply(integ, Batch{
		Events: []Observation{
			{ExternalID: "direct", IP: "203.0.113.7", Active: true},
			{ExternalID: "narrow", IP: "198.51.100.3", Active: true},
			{ExternalID: "wide", IP: "198.51.100.200", Active: true},
			{ExternalID: "unassigned", IP: "203.0.113.8", Active: true},
			{ExternalID: "unknown", IP: "192.0.2.50", Active: true},
		},
		Protected: []ProtectedObservation{{IP: "198.51.100.0/26", Mitigation: MitigationAuto}, {IP: "203.0.113.7", Mitigation: MitigationAuto}},
	})
	want := map[string]*string{"direct": &direct, "narrow": &routedNarrow, "wide": &routedWide, "unassigned": nil, "unknown": nil}
	for ext, asset := range want {
		got := e.event(integ, ext).AssetID
		if (got == nil) != (asset == nil) || (got != nil && *got != *asset) {
			t.Errorf("%s: asset = %v, want %v", ext, got, asset)
		}
	}
	prot := e.protectedRows(integ)
	if prot["198.51.100.0/26"] != "auto/attacked/"+routedWide || prot["203.0.113.7"] != "auto/attacked/"+direct {
		t.Fatalf("protected = %v", prot)
	}

	// IPAM changes are followed while the attack is active.
	e.exec(`UPDATE ip_addresses SET asset_id = $1 WHERE address = '203.0.113.8'`, direct)
	e.apply(integ, Batch{Events: []Observation{{ExternalID: "unassigned", IP: "203.0.113.8", Active: true}}})
	if got := e.event(integ, "unassigned").AssetID; got == nil || *got != direct {
		t.Fatalf("asset not refreshed: %v", got)
	}
}

func TestStoreProtectedIPs(t *testing.T) {
	e := newEnv(t)
	integ := e.integration(TypeOVH, "ovh", true, map[string]any{}, nil)
	e.apply(integ, Batch{
		Events: []Observation{{ExternalID: "x", IP: "203.0.113.7", Active: true}},
		Protected: []ProtectedObservation{
			{IP: "203.0.113.0/24", Mitigation: MitigationAuto},
			{IP: "203.0.113.7", Mitigation: MitigationAuto, UnderAttack: true},
			{IP: "203.0.113.9", Mitigation: MitigationPermanent},
		},
		ReplaceProtected: true, EndMissing: true,
	})
	got := e.protectedRows(integ)
	want := map[string]string{
		"203.0.113.0/24": "auto/attacked/", // contains an active attack
		"203.0.113.7":    "auto/attacked/",
		"203.0.113.9":    "permanent/calm/",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("protected = %v, want %v", got, want)
	}
	// Attack over, permanent entry removed.
	e.apply(integ, Batch{
		Protected:        []ProtectedObservation{{IP: "203.0.113.0/24", Mitigation: MitigationAuto}},
		ReplaceProtected: true, EndMissing: true,
	})
	got = e.protectedRows(integ)
	if !reflect.DeepEqual(got, map[string]string{"203.0.113.0/24": "auto/calm/"}) {
		t.Fatalf("protected = %v", got)
	}
	// Non-replacing batches keep rows and still refresh under_attack.
	e.apply(integ, Batch{
		Events:    []Observation{{ExternalID: "y", IP: "203.0.113.20", Active: true}},
		Protected: []ProtectedObservation{{IP: "203.0.113.20", Mitigation: MitigationUnknown, UnderAttack: true}},
	})
	got = e.protectedRows(integ)
	if got["203.0.113.0/24"] != "auto/attacked/" || got["203.0.113.20"] != "unknown/attacked/" {
		t.Fatalf("protected = %v", got)
	}
}

func TestStoreActiveEventsByIP(t *testing.T) {
	e := newEnv(t)
	integ := e.integration(TypeOVH, "ovh", true, map[string]any{}, nil)
	start := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	e.apply(integ, Batch{Events: []Observation{
		{ExternalID: "ovh:203.0.113.7:1", IP: "203.0.113.7", Active: true, StartedAt: start},
		{ExternalID: "ovh:203.0.113.8:1", IP: "203.0.113.8", Active: false},
	}})
	got, err := e.mod.store.activeEventsByIP(t.Context(), integ)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["203.0.113.7"].ExternalID != "ovh:203.0.113.7:1" || !got["203.0.113.7"].StartedAt.Equal(start) {
		t.Fatalf("active = %+v", got)
	}
}
