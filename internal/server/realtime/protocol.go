package realtime

import (
	"encoding/json"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

// Client → server message types.
const (
	msgSubscribe   = "subscribe"
	msgUnsubscribe = "unsubscribe"
	msgPing        = "ping"
)

// maxTopicsPerMessage bounds the topic list of one (un)subscribe message.
const maxTopicsPerMessage = 16

// clientMessage is a decoded client → server message.
type clientMessage struct {
	Type   string   `json:"type"`
	Topics []string `json:"topics"`
}

// parseClientMessage decodes a client message. ok is false for malformed
// JSON, unknown types and (un)subscribe messages listing no topic or more than
// maxTopicsPerMessage; the session ignores those (forward compatibility).
// Unknown topic names are filtered later, against the client's permissions.
func parseClientMessage(data []byte) (clientMessage, bool) {
	var m clientMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return clientMessage{}, false
	}
	switch m.Type {
	case msgPing:
		return clientMessage{Type: msgPing}, true
	case msgSubscribe, msgUnsubscribe:
		if len(m.Topics) == 0 || len(m.Topics) > maxTopicsPerMessage {
			return clientMessage{}, false
		}
		return m, true
	default:
		return clientMessage{}, false
	}
}

// eventMessage is the server → client envelope of a bus event.
type eventMessage struct {
	Type  string    `json:"type"`
	Topic string    `json:"topic"`
	Event string    `json:"event"`
	Data  any       `json:"data"`
	At    time.Time `json:"at"`
}

// pongMessage answers a client ping.
var pongMessage = []byte(`{"type":"pong"}`)

// encodeEvent serialises an event once; the bytes are shared by every
// recipient.
func encodeEvent(topic string, e events.Event) ([]byte, error) {
	return json.Marshal(eventMessage{
		Type:  "event",
		Topic: topic,
		Event: e.Type,
		Data:  e.Data,
		At:    e.At.UTC(),
	})
}
