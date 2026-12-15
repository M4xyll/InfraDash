package ddos

import (
	"testing"
	"time"
)

func i64(v int64) *int64 { return &v }

func TestNewEventState(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	st, ch := newEventState(Observation{Active: true, Vector: "UDP", PeakBps: i64(10)}, now)
	if ch != changeStarted || st.Status != StatusActive || !st.StartedAt.Equal(now) || st.EndedAt != nil {
		t.Fatalf("active: %+v %v", st, ch)
	}
	started := now.Add(-time.Hour)
	st, ch = newEventState(Observation{Active: false, StartedAt: started}, now)
	if ch != changeEnded || st.Status != StatusEnded || st.EndedAt == nil || !st.EndedAt.Equal(now) {
		t.Fatalf("ended without end time: %+v %v", st, ch)
	}
	st, _ = newEventState(Observation{Active: false, StartedAt: started, EndedAt: started.Add(-time.Minute)}, now)
	if !st.EndedAt.Equal(started) {
		t.Fatalf("ended_at before started_at not clamped: %v", st.EndedAt)
	}
}

func TestMergeEvent(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	start := now.Add(-30 * time.Minute)
	active := eventState{Status: StatusActive, Vector: "UDP flood", PeakBps: i64(1000), StartedAt: start, Details: map[string]any{}}
	ended := active
	endedAt := now.Add(-10 * time.Minute)
	ended.Status, ended.EndedAt = StatusEnded, &endedAt

	tests := []struct {
		name       string
		cur        eventState
		obs        Observation
		wantChange change
		wantDirty  bool
		check      func(t *testing.T, next eventState)
	}{
		{
			name: "same report is a no-op", cur: active,
			obs:        Observation{Active: true, Vector: "UDP flood", PeakBps: i64(1000)},
			wantChange: changeNone, wantDirty: false,
		},
		{
			name: "lower peak keeps the maximum", cur: active,
			obs:        Observation{Active: true, PeakBps: i64(10)},
			wantChange: changeNone, wantDirty: false,
			check: func(t *testing.T, next eventState) {
				if *next.PeakBps != 1000 || next.Vector != "UDP flood" {
					t.Fatalf("peak/vector lost: %+v", next)
				}
			},
		},
		{
			name: "higher peak is an update", cur: active,
			obs:        Observation{Active: true, PeakBps: i64(5000)},
			wantChange: changeUpdated, wantDirty: true,
			check: func(t *testing.T, next eventState) {
				if *next.PeakBps != 5000 {
					t.Fatalf("peak = %d", *next.PeakBps)
				}
			},
		},
		{
			name: "first pps is an update", cur: active,
			obs:        Observation{Active: true, PeakPps: i64(7)},
			wantChange: changeUpdated, wantDirty: true,
		},
		{
			name: "vector change is an update", cur: active,
			obs:        Observation{Active: true, Vector: "SYN flood"},
			wantChange: changeUpdated, wantDirty: true,
		},
		{
			name: "details only change is silent but stored", cur: active,
			obs:        Observation{Active: true, Details: map[string]any{"k": "v"}},
			wantChange: changeNone, wantDirty: true,
		},
		{
			name: "earlier start is stored silently", cur: active,
			obs:        Observation{Active: true, StartedAt: start.Add(-time.Minute)},
			wantChange: changeNone, wantDirty: true,
			check: func(t *testing.T, next eventState) {
				if !next.StartedAt.Equal(start.Add(-time.Minute)) {
					t.Fatalf("started_at = %v", next.StartedAt)
				}
			},
		},
		{
			name: "later start is ignored", cur: active,
			obs:        Observation{Active: true, StartedAt: now},
			wantChange: changeNone, wantDirty: false,
		},
		{
			name: "active to ended uses the reported end", cur: active,
			obs:        Observation{Active: false, EndedAt: now.Add(-time.Minute)},
			wantChange: changeEnded, wantDirty: true,
			check: func(t *testing.T, next eventState) {
				if next.Status != StatusEnded || !next.EndedAt.Equal(now.Add(-time.Minute)) {
					t.Fatalf("next = %+v", next)
				}
			},
		},
		{
			name: "active to ended without end time ends now", cur: active,
			obs:        Observation{Active: false},
			wantChange: changeEnded, wantDirty: true,
			check: func(t *testing.T, next eventState) {
				if !next.EndedAt.Equal(now) {
					t.Fatalf("ended_at = %v", next.EndedAt)
				}
			},
		},
		{
			name: "ended reported active again is reopened", cur: ended,
			obs:        Observation{Active: true},
			wantChange: changeUpdated, wantDirty: true,
			check: func(t *testing.T, next eventState) {
				if next.Status != StatusActive || next.EndedAt != nil {
					t.Fatalf("next = %+v", next)
				}
			},
		},
		{
			name: "ended reported ended again is a no-op", cur: ended,
			obs:        Observation{Active: false},
			wantChange: changeNone, wantDirty: false,
		},
		{
			name: "ended with a corrected end time", cur: ended,
			obs:        Observation{Active: false, EndedAt: now.Add(-5 * time.Minute)},
			wantChange: changeNone, wantDirty: true,
		},
		{
			name: "ended with a higher peak is an update", cur: ended,
			obs:        Observation{Active: false, PeakBps: i64(99999)},
			wantChange: changeUpdated, wantDirty: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next, ch, dirty := mergeEvent(tc.cur, tc.obs, now)
			if ch != tc.wantChange || dirty != tc.wantDirty {
				t.Fatalf("change=%v dirty=%v, want %v %v (next %+v)", ch, dirty, tc.wantChange, tc.wantDirty, next)
			}
			if tc.check != nil {
				tc.check(t, next)
			}
		})
	}
}

func TestAppendPendingCollapses(t *testing.T) {
	var l []pendingEvent
	l = appendPending(l, "a", changeStarted)
	l = appendPending(l, "a", changeUpdated) // covered by the start
	l = appendPending(l, "a", changeNone)
	l = appendPending(l, "b", changeUpdated)
	l = appendPending(l, "b", changeUpdated)
	l = appendPending(l, "a", changeEnded)
	want := []pendingEvent{{"a", changeStarted}, {"b", changeUpdated}, {"a", changeEnded}}
	if len(l) != len(want) {
		t.Fatalf("pending = %+v", l)
	}
	for i := range want {
		if l[i] != want[i] {
			t.Fatalf("pending = %+v, want %+v", l, want)
		}
	}
}

func TestMergeProtected(t *testing.T) {
	got := mergeProtected([]ProtectedObservation{
		{IP: "203.0.113.0/24", Mitigation: MitigationAuto},
		{IP: "203.0.113.7", Mitigation: MitigationAuto, UnderAttack: true},
		{IP: "203.0.113.7/32", Mitigation: MitigationPermanent},
		{IP: "203.0.113.9/24", Mitigation: "weird"}, // same block once masked
		{IP: "not an ip"},
		{IP: "::ffff:198.51.100.1", Mitigation: MitigationOff},
	})
	want := []ProtectedObservation{
		{IP: "203.0.113.0/24", Mitigation: MitigationAuto},
		{IP: "203.0.113.7", Mitigation: MitigationPermanent, UnderAttack: true},
		{IP: "198.51.100.1", Mitigation: MitigationOff},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}
