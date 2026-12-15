package ddos

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func TestWebhookPayloadValid(t *testing.T) {
	p, err := decodeWebhookPayload([]byte(`{"events":[
		{"id":"a1","ip":"203.0.113.7","status":"active","vector":"UDP","peak_bps":1.5e9,"peak_pps":12,"started_at":"2026-03-01T10:00:00+02:00"},
		{"id":"a2","ip":"2001:db8::7","status":"ended","started_at":"2026-03-01T08:00:00Z","ended_at":"2026-03-01T08:05:00Z"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	obs, err := p.toObservations()
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != 2 || !obs[0].Active || *obs[0].PeakBps != 1_500_000_000 || obs[0].StartedAt.Hour() != 8 ||
		obs[1].Active || obs[1].EndedAt.IsZero() {
		t.Fatalf("observations = %+v", obs)
	}
}

func TestWebhookPayloadInvalid(t *testing.T) {
	tests := []struct {
		name, body, field string
		status            int
	}{
		{"malformed", `{"events":[`, "", http.StatusBadRequest},
		{"unknown field", `{"events":[],"extra":1}`, "extra", http.StatusUnprocessableEntity},
		{"unknown event field", `{"events":[{"id":"a","ip":"192.0.2.1","status":"active","x":1}]}`, "x", http.StatusUnprocessableEntity},
		{"trailing data", `{"events":[]} {}`, "", http.StatusBadRequest},
		{"missing events", `{}`, "events", http.StatusUnprocessableEntity},
		{"bad ip", `{"events":[{"id":"a","ip":"192.0.2.0/24","status":"active"}]}`, "events[0].ip", http.StatusUnprocessableEntity},
		{"bad status", `{"events":[{"id":"a","ip":"192.0.2.1","status":"over"}]}`, "events[0].status", http.StatusUnprocessableEntity},
		{"missing id", `{"events":[{"ip":"192.0.2.1","status":"active"}]}`, "events[0].id", http.StatusUnprocessableEntity},
		{"negative peak", `{"events":[{"id":"a","ip":"192.0.2.1","status":"active","peak_pps":-1}]}`, "events[0].peak_pps", http.StatusUnprocessableEntity},
		{"string peak", `{"events":[{"id":"a","ip":"192.0.2.1","status":"active","peak_bps":"1"}]}`, "~peak_bps", http.StatusUnprocessableEntity},
		{"bad time", `{"events":[{"id":"a","ip":"192.0.2.1","status":"active","started_at":"yesterday"}]}`, "", http.StatusBadRequest},
		{"end before start", `{"events":[{"id":"a","ip":"192.0.2.1","status":"ended","started_at":"2026-03-01T10:00:00Z","ended_at":"2026-03-01T09:00:00Z"}]}`, "events[0].ended_at", http.StatusUnprocessableEntity},
		{"too many", tooManyEvents(), "events", http.StatusUnprocessableEntity},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := decodeWebhookPayload([]byte(tc.body))
			if err == nil {
				_, err = p.toObservations()
			}
			apiErr, ok := httpx.AsError(err)
			if !ok {
				t.Fatalf("error = %v, want API error", err)
			}
			if apiErr.Status != tc.status {
				t.Fatalf("status = %d, want %d (%v)", apiErr.Status, tc.status, apiErr)
			}
			if suffix, ok := strings.CutPrefix(tc.field, "~"); ok {
				// The decoder's field path format varies across Go versions.
				found := false
				for k := range apiErr.Details {
					found = found || strings.HasSuffix(k, suffix)
				}
				if !found {
					t.Fatalf("details = %v, want a key ending in %q", apiErr.Details, suffix)
				}
			} else if tc.field != "" {
				if _, ok := apiErr.Details[tc.field]; !ok {
					t.Fatalf("details = %v, want key %q", apiErr.Details, tc.field)
				}
			}
		})
	}
}

func tooManyEvents() string {
	parts := make([]string, maxWebhookEvents+1)
	for i := range parts {
		parts[i] = fmt.Sprintf(`{"id":"e%d","ip":"192.0.2.1","status":"active"}`, i)
	}
	return `{"events":[` + strings.Join(parts, ",") + `]}`
}
