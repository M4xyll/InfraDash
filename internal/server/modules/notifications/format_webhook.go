package notifications

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// webhookPayload is the JSON body POSTed to generic webhooks.
type webhookPayload struct {
	Event    string          `json:"event"`
	Data     any             `json:"data"`
	At       string          `json:"at"`
	Instance webhookInstance `json:"instance"`
}

type webhookInstance struct {
	Name string  `json:"name"`
	URL  *string `json:"url"`
}

func formatWebhook(msg *Message, inst instanceInfo) ([]byte, error) {
	p := webhookPayload{
		Event:    msg.Event,
		Data:     msg.Data,
		At:       msg.At.UTC().Format(time.RFC3339),
		Instance: webhookInstance{Name: inst.Name},
	}
	if p.Data == nil {
		p.Data = map[string]any{}
	}
	if inst.URL != "" {
		u := inst.URL
		p.Instance.URL = &u
	}
	return marshalJSON(p)
}

// signBody returns the X-InfraDash-Signature value for body:
// "sha256=" + hex(HMAC-SHA256(secret, body)).
func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
