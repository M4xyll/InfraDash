package notifications_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/modules/notifications"
)

func TestTestEndpoint(t *testing.T) {
	h := newHarness(t)
	rcv := newReceiver(t)
	ch := h.createWebhook("Ops", rcv.URL+"/hook", []string{"asset.down"})

	var res struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	r := h.admin.Do(http.MethodPost, channelsPath+"/"+ch.ID+"/test", nil).Expect(t, 200)
	assertExactKeys(t, "test result", r.Body, "ok", "message")
	r.JSON(t, &res)
	if !res.OK {
		t.Fatalf("test failed: %s", res.Message)
	}
	b := decodeWebhook(t, rcv.next(t))
	if b.Event != "test" || b.Instance.Name != "Test Lab" || b.Instance.URL != nil {
		t.Fatalf("test payload %+v", b)
	}
	var got notifications.Channel
	h.admin.Do(http.MethodGet, channelsPath+"/"+ch.ID, nil).Expect(t, 200).JSON(t, &got)
	if got.LastSentAt == nil || got.LastError != "" {
		t.Fatalf("after success %+v", got)
	}

	// A failing receiver: 200 with ok=false, last_error recorded, never the URL.
	rcv.setStatus(http.StatusInternalServerError)
	h.admin.Do(http.MethodPost, channelsPath+"/"+ch.ID+"/test", nil).Expect(t, 200).JSON(t, &res)
	rcv.next(t)
	if res.OK || !strings.HasPrefix(res.Message, "Delivery failed: HTTP 500 from 127.0.0.1") || strings.Contains(res.Message, "/hook") {
		t.Fatalf("failure result %+v", res)
	}
	h.admin.Do(http.MethodGet, channelsPath+"/"+ch.ID, nil).Expect(t, 200).JSON(t, &got)
	if got.LastError != "HTTP 500 from 127.0.0.1" {
		t.Fatalf("last_error %q", got.LastError)
	}
	if authtest.CountAudit(t, h.pool, "notification.channel.test", true) != 1 ||
		authtest.CountAudit(t, h.pool, "notification.channel.test", false) != 1 {
		t.Fatal("test calls must be audited with their outcome")
	}

	// Rate limited per channel.
	status := 0
	for i := 0; i < 12 && status != http.StatusTooManyRequests; i++ {
		resp := h.admin.Do(http.MethodPost, channelsPath+"/"+ch.ID+"/test", nil)
		status = resp.Status
		if status == http.StatusTooManyRequests && resp.Header.Get("Retry-After") == "" {
			t.Fatal("429 without Retry-After")
		}
	}
	if status != http.StatusTooManyRequests {
		t.Fatal("test endpoint is not rate limited")
	}
	h.admin.Do(http.MethodPost, channelsPath+"/00000000-0000-4000-8000-000000000000/test", nil).Expect(t, 404)
}

func TestDispatcherEndToEnd(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := h.mod.Start(ctx); err != nil {
		t.Fatal(err)
	}
	rcv := newReceiver(t)
	ch := h.createWebhook("Ops", rcv.URL+"/hook", []string{"asset.down", "agent.offline", "ddos.started"})
	disabledRcv := newReceiver(t)
	disabled := h.createWebhook("Muted", disabledRcv.URL, []string{"asset.down"})
	h.admin.Do(http.MethodPatch, channelsPath+"/"+disabled.ID, map[string]any{"enabled": false}).Expect(t, 200)

	var assetID string
	h.scalar(&assetID, `INSERT INTO assets (kind, name) VALUES ('server', 'web-01') RETURNING id`)

	h.deps.Bus.Publish(events.AssetStatusChanged, events.AssetStatusChangedData{
		AssetID: assetID, Kind: "server", Name: "web-01", From: "up", To: "down", Reason: "agent offline"})
	b := decodeWebhook(t, rcv.next(t))
	var asset events.AssetStatusChangedData
	if err := json.Unmarshal(b.Data, &asset); err != nil || b.Event != "asset.down" || asset.AssetID != assetID {
		t.Fatalf("asset.down payload %+v %v", b, err)
	}

	// Not subscribed: asset.up is not delivered.
	h.deps.Bus.Publish(events.AssetStatusChanged, events.AssetStatusChangedData{
		AssetID: assetID, Kind: "server", Name: "web-01", From: "down", To: "up"})

	h.deps.Bus.Publish(events.AgentConnectionChanged, events.AgentConnectionChangedData{
		AgentID: "11111111-1111-4111-8111-111111111111", AssetID: assetID, Online: false})
	b = decodeWebhook(t, rcv.next(t))
	var agent struct {
		AssetName string `json:"asset_name"`
		Online    bool   `json:"online"`
	}
	if err := json.Unmarshal(b.Data, &agent); err != nil || b.Event != "agent.offline" || agent.AssetName != "web-01" {
		t.Fatalf("agent.offline payload %s %v", b.Data, err)
	}

	// DDoS payloads are forwarded as published.
	h.deps.Bus.Publish(events.DDoSEventStarted, map[string]any{
		"id": "d1", "ip": "203.0.113.5", "status": "active", "vector": "UDP flood", "peak_bps": 1.2e9,
		"integration": map[string]any{"id": "i1", "name": "OVH", "type": "ddos_ovh"}})
	b = decodeWebhook(t, rcv.next(t))
	if b.Event != "ddos.started" || !strings.Contains(string(b.Data), `"ddos_ovh"`) {
		t.Fatalf("ddos payload %+v", b)
	}

	rcv.none(t, 300*time.Millisecond)
	disabledRcv.none(t, 10*time.Millisecond)

	// Outcome recorded on the channel.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var got notifications.Channel
		h.admin.Do(http.MethodGet, channelsPath+"/"+ch.ID, nil).Expect(t, 200).JSON(t, &got)
		if got.LastSentAt != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("last_sent_at never recorded")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Cache invalidation: re-enabling the muted channel takes effect at once.
	h.admin.Do(http.MethodPatch, channelsPath+"/"+disabled.ID, map[string]any{"enabled": true}).Expect(t, 200)
	h.deps.Bus.Publish(events.AssetStatusChanged, events.AssetStatusChangedData{
		AssetID: "22222222-2222-4222-8222-222222222222", Kind: "vm", Name: "vm-02", From: "up", To: "down"})
	if b := decodeWebhook(t, disabledRcv.next(t)); b.Event != "asset.down" {
		t.Fatalf("re-enabled channel got %s", b.Event)
	}

	if err := h.mod.Start(ctx); err == nil {
		t.Fatal("starting twice must fail")
	}
}
