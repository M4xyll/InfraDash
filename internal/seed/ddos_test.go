package seed

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/modules/ddos"
)

// The seeder signs like the server verifies (shared contract, docs/api.md).
func TestSignWebhookMatchesTheServer(t *testing.T) {
	body := []byte(`{"events":[]}`)
	got := SignWebhook("0123456789abcdef0123", 1700000000, body)
	if want := ddos.SignWebhook("0123456789abcdef0123", strconv.Itoa(1700000000), body); got != want {
		t.Fatalf("signature %s, server computes %s", got, want)
	}
}

func TestHistoryEvents(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	ev := p.HistoryEvents(testAnchor)
	active := 0
	for _, e := range ev {
		switch e.Status {
		case "active":
			active++
			if e.EndedAt != nil {
				t.Fatalf("active event %s has an end", e.ID)
			}
		case "ended":
			if e.EndedAt == nil || e.EndedAt.Before(e.StartedAt) || e.EndedAt.After(testAnchor) {
				t.Fatalf("ended event %s is incoherent", e.ID)
			}
		}
		if e.StartedAt.Before(testAnchor.Add(-31*24*time.Hour)) || e.PeakBps <= 0 || e.PeakPps <= 0 {
			t.Fatalf("event %+v is out of range", e)
		}
	}
	if active != 1 || len(ev) != len(p.Attacks) {
		t.Fatalf("%d events, %d active", len(ev), active)
	}
}

func TestLiveEvents(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	at := testAnchor.Add(3*time.Hour + 17*time.Minute)
	if !reflect.DeepEqual(p.LiveEvents(testAnchor, at), p.LiveEvents(testAnchor, at)) {
		t.Fatal("live events are not deterministic")
	}
	// Over a few hours, short attacks start and end, and an ended attack
	// never comes back as active (the server keeps ended ones final).
	ended := map[string]bool{}
	seen := 0
	var lastPeak int64
	for m := 0; m < 6*60; m++ {
		for _, e := range p.LiveEvents(testAnchor, testAnchor.Add(time.Duration(m)*time.Minute)) {
			if e.ID == p.Attacks[len(p.Attacks)-1].ID && e.Status == "active" {
				lastPeak = e.PeakBps
			}
			if ended[e.ID] && e.Status == "active" {
				t.Fatalf("%s is active again after it ended", e.ID)
			}
			if e.Status == "ended" {
				ended[e.ID] = true
			}
			seen++
		}
	}
	if len(ended) < 5 || seen == 0 || lastPeak == 0 {
		t.Fatalf("expected several short attacks over 6 hours, got %d ended", len(ended))
	}
}
