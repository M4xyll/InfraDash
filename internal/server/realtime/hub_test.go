package realtime

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func drain(c *client) []map[string]any {
	var out []map[string]any
	for {
		select {
		case b := <-c.send:
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			out = append(out, m)
		default:
			return out
		}
	}
}

func TestAllowedTopics(t *testing.T) {
	tests := []struct {
		perms []string
		want  []string
	}{
		{nil, nil},
		{[]string{identity.PermAll}, []string{"status", "inventory", "metrics", "ddos", "energy"}},
		{[]string{identity.PermAssetsRead}, []string{"status", "inventory"}},
		{[]string{identity.PermOverviewRead}, []string{"status", "metrics", "ddos"}}, // kiosk
		{[]string{identity.PermMetricsRead}, []string{"metrics"}},
		{[]string{identity.PermDDoSRead, identity.PermIPAMRead}, []string{"ddos"}},
		{[]string{identity.PermEnergyRead}, []string{"energy"}},
	}
	for _, tt := range tests {
		got := allowedTopics(&identity.Principal{Permissions: tt.perms})
		if len(got) != len(tt.want) {
			t.Errorf("perms %v: got %v, want %v", tt.perms, got, tt.want)
			continue
		}
		for _, topic := range tt.want {
			if !got[topic] {
				t.Errorf("perms %v: missing topic %s", tt.perms, topic)
			}
		}
	}
}

func TestBroadcastPermissionFiltering(t *testing.T) {
	h := newHub(discardLogger(), 10, 10)
	assets := newClient(&identity.Principal{UserID: "a", Permissions: []string{identity.PermAssetsRead}}, 16)
	kiosk := newClient(&identity.Principal{UserID: "k", Permissions: []string{identity.PermOverviewRead}}, 16)
	nobody := newClient(&identity.Principal{UserID: "n"}, 16)
	for _, c := range []*client{assets, kiosk, nobody} {
		if err := h.register(c); err != nil {
			t.Fatal(err)
		}
		c.subscribe([]string{"status", "inventory", "metrics", "ddos", "bogus"})
	}

	h.broadcast(events.Event{Type: events.AssetStatusChanged, At: time.Now()})
	h.broadcast(events.Event{Type: events.AssetCreated, At: time.Now()})
	h.broadcast(events.Event{Type: events.MetricsLive, At: time.Now()})
	h.broadcast(events.Event{Type: events.DDoSEventStarted, At: time.Now()})
	h.broadcast(events.Event{Type: events.BackupFailed, At: time.Now()}) // internal only

	topicsOf := func(msgs []map[string]any) []string {
		var out []string
		for _, m := range msgs {
			out = append(out, m["topic"].(string))
		}
		return out
	}
	if got := topicsOf(drain(assets)); len(got) != 2 || got[0] != "status" || got[1] != "inventory" {
		t.Fatalf("assets:read received %v", got)
	}
	if got := topicsOf(drain(kiosk)); len(got) != 3 || got[0] != "status" || got[1] != "metrics" || got[2] != "ddos" {
		t.Fatalf("overview:read received %v", got)
	}
	if got := drain(nobody); len(got) != 0 {
		t.Fatalf("principal without permissions received %v", got)
	}
}

func TestBroadcastOnlySubscribedTopics(t *testing.T) {
	h := newHub(discardLogger(), 10, 10)
	c := newClient(&identity.Principal{UserID: "a", Permissions: []string{identity.PermAll}}, 16)
	_ = h.register(c)
	c.subscribe([]string{"metrics"})
	h.broadcast(events.Event{Type: events.AssetStatusChanged})
	h.broadcast(events.Event{Type: events.BandwidthTotal})
	if got := drain(c); len(got) != 1 || got[0]["event"] != events.BandwidthTotal {
		t.Fatalf("got %v", got)
	}
	c.unsubscribe([]string{"metrics"})
	h.broadcast(events.Event{Type: events.BandwidthTotal})
	if got := drain(c); len(got) != 0 {
		t.Fatalf("unsubscribed client received %v", got)
	}
}

func TestSlowClientTerminated(t *testing.T) {
	h := newHub(discardLogger(), 10, 10)
	c := newClient(&identity.Principal{UserID: "a", Permissions: []string{identity.PermAll}}, 2)
	_ = h.register(c)
	c.subscribe([]string{"status"})
	for range 3 {
		h.broadcast(events.Event{Type: events.AssetStatusChanged})
	}
	select {
	case <-c.stop:
	default:
		t.Fatal("overflowing client must be terminated")
	}
	if c.stopCode != websocket.StatusPolicyViolation {
		t.Fatalf("stop code = %v", c.stopCode)
	}
}

func TestConnectionLimits(t *testing.T) {
	h := newHub(discardLogger(), 3, 2)
	mk := func(user string) *client { return newClient(&identity.Principal{UserID: user}, 1) }
	a1, a2, a3 := mk("a"), mk("a"), mk("a")
	if h.register(a1) != nil || h.register(a2) != nil {
		t.Fatal("registrations within limits failed")
	}
	if err := h.register(a3); err != errTooManyForUser {
		t.Fatalf("per-user limit: %v", err)
	}
	if err := h.register(mk("b")); err != nil {
		t.Fatal(err)
	}
	if err := h.register(mk("c")); err != errTooManyConnections {
		t.Fatalf("total limit: %v", err)
	}
	h.unregister(a1)
	h.unregister(a1) // idempotent
	if err := h.register(a3); err != nil {
		t.Fatalf("slot must be freed: %v", err)
	}
}

func TestShutdownDrains(t *testing.T) {
	h := newHub(discardLogger(), 10, 10)
	c := newClient(&identity.Principal{UserID: "a"}, 1)
	_ = h.register(c)
	h.shutdown()
	h.shutdown() // idempotent
	select {
	case <-c.stop:
	default:
		t.Fatal("client not terminated on shutdown")
	}
	if c.stopCode != websocket.StatusGoingAway {
		t.Fatalf("stop code = %v", c.stopCode)
	}
	if err := h.register(newClient(&identity.Principal{UserID: "b"}, 1)); err != errHubClosed {
		t.Fatalf("register after shutdown: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := h.wait(ctx); err == nil {
		t.Fatal("wait must block while a client is connected")
	}
	h.unregister(c)
	if err := h.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
}
