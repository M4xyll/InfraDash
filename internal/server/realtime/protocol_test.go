package realtime

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

func TestParseClientMessage(t *testing.T) {
	many := `["` + strings.Repeat(`a","`, 16) + `a"]` // 17 topics
	tests := []struct {
		in     string
		ok     bool
		typ    string
		topics int
	}{
		{`{"type":"ping"}`, true, msgPing, 0},
		{`{"type":"ping","topics":["status"]}`, true, msgPing, 0},
		{`{"type":"subscribe","topics":["status","metrics"]}`, true, msgSubscribe, 2},
		{`{"type":"unsubscribe","topics":["status"]}`, true, msgUnsubscribe, 1},
		{`{"type":"subscribe","topics":["unknown-topic"]}`, true, msgSubscribe, 1},
		{`{"type":"subscribe"}`, false, "", 0},
		{`{"type":"subscribe","topics":[]}`, false, "", 0},
		{`{"type":"subscribe","topics":` + many + `}`, false, "", 0},
		{`{"type":"subscribe","topics":"status"}`, false, "", 0},
		{`{"type":"hello"}`, false, "", 0},
		{`{"type":"SUBSCRIBE","topics":["status"]}`, false, "", 0},
		{`not json`, false, "", 0},
		{``, false, "", 0},
		{`[]`, false, "", 0},
	}
	for _, tt := range tests {
		m, ok := parseClientMessage([]byte(tt.in))
		if ok != tt.ok || m.Type != tt.typ || len(m.Topics) != tt.topics {
			t.Errorf("parseClientMessage(%s) = %+v, %v", tt.in, m, ok)
		}
	}
}

func TestEncodeEvent(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	b, err := encodeEvent(events.TopicStatus, events.Event{
		Type: events.AssetStatusChanged,
		Data: events.AssetStatusChangedData{AssetID: "a1", Kind: "server", From: "up", To: "down"},
		At:   at,
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got["type"] != "event" || got["topic"] != "status" || got["event"] != "asset.status_changed" ||
		got["at"] != "2026-01-02T02:04:05Z" {
		t.Fatalf("unexpected envelope %s", b)
	}
	if data, _ := got["data"].(map[string]any); data["asset_id"] != "a1" || data["to"] != "down" {
		t.Fatalf("unexpected data %s", b)
	}
}
