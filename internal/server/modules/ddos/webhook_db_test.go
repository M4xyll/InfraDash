package ddos

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/auth/authtest"
)

const testSigningSecret = "a-long-random-signing-secret-0123"

type hookRequest struct {
	id, body, ts, sig, ip string
	contentType           string
}

func (e *env) hook(r hookRequest) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, WebhookPathPrefix+r.id, strings.NewReader(r.body))
	if r.contentType != "" {
		req.Header.Set("Content-Type", r.contentType)
	}
	if r.ts != "" {
		req.Header.Set(HeaderWebhookTimestamp, r.ts)
	}
	if r.sig != "" {
		req.Header.Set(HeaderWebhookSignature, r.sig)
	}
	if r.ip != "" {
		req.Header.Set(authtest.ClientIPHeader, r.ip)
	}
	rec := httptest.NewRecorder()
	e.hooks.ServeHTTP(rec, req)
	return rec
}

// signed builds a correctly signed request for body.
func signed(id, body string, at time.Time) hookRequest {
	ts := strconv.FormatInt(at.Unix(), 10)
	return hookRequest{id: id, body: body, ts: ts, sig: SignWebhook(testSigningSecret, ts, []byte(body)), contentType: "application/json"}
}

func TestWebhookAccepts(t *testing.T) {
	e := newEnv(t)
	id := e.integration(TypeWebhook, "Edge hook", true, map[string]any{}, map[string]string{webhookSecretKey: testSigningSecret})
	body := `{"events":[
		{"id":"atk-1","ip":"203.0.113.7","status":"active","vector":"UDP flood","peak_bps":2e9,"started_at":"2026-03-01T10:00:00Z"},
		{"id":"atk-0","ip":"203.0.113.8","status":"ended","started_at":"2026-03-01T08:00:00Z","ended_at":"2026-03-01T08:10:00Z"}
	]}`
	rec := e.hook(signed(id, body, time.Now()))
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != `{"accepted":2}` {
		t.Fatalf("response %d %s", rec.Code, rec.Body)
	}
	if row := e.event(id, "atk-1"); row.Status != StatusActive || *row.PeakBps != 2_000_000_000 || row.Vector != "UDP flood" {
		t.Fatalf("atk-1 = %+v", row)
	}
	if row := e.event(id, "atk-0"); row.Status != StatusEnded || row.EndedAt == nil {
		t.Fatalf("atk-0 = %+v", row)
	}
	got := e.bus.take(t, 2)
	if len(got) != 2 || got[0] != "ddos.event_started:atk-1" || got[1] != "ddos.event_ended:atk-0" {
		t.Fatalf("events = %v", got)
	}
	if prot := e.protectedRows(id); prot["203.0.113.7"] != "unknown/attacked/" || prot["203.0.113.8"] != "unknown/calm/" {
		t.Fatalf("protected = %v", prot)
	}
	if n := authtest.CountAudit(t, e.pool, "ddos_event.ingest", true); n != 1 {
		t.Fatalf("audit entries = %d", n)
	}
	// A verified delivery is the health signal of a webhook integration.
	var status string
	var synced bool
	e.scalar(&status, `SELECT status FROM integrations WHERE id = $1`, id)
	e.scalar(&synced, `SELECT last_sync_at IS NOT NULL FROM integrations WHERE id = $1`, id)
	if status != "ok" || !synced {
		t.Fatalf("integration after a delivery: status %q, last_sync_at set %v", status, synced)
	}

	// The end of atk-1 arrives later; absence never ends webhook events.
	rec = e.hook(signed(id, `{"events":[{"id":"atk-1","ip":"203.0.113.7","status":"ended"}]}`, time.Now()))
	if rec.Code != http.StatusAccepted || e.event(id, "atk-1").Status != StatusEnded {
		t.Fatalf("end: %d %s", rec.Code, rec.Body)
	}
	e.bus.take(t, 1)
	// A late (retried) "active" delivery must not reopen it.
	rec = e.hook(signed(id, `{"events":[{"id":"atk-1","ip":"203.0.113.7","status":"active","peak_bps":3e9}]}`, time.Now()))
	if row := e.event(id, "atk-1"); rec.Code != http.StatusAccepted || row.Status != StatusEnded || *row.PeakBps != 3_000_000_000 {
		t.Fatalf("late active: %d %+v", rec.Code, row)
	}
	if got := e.bus.take(t, 1); len(got) != 1 || got[0] != "ddos.event_updated:atk-1" {
		t.Fatalf("events = %v", got)
	}
	rec = e.hook(signed(id, `{"events":[]}`, time.Now()))
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != `{"accepted":0}` {
		t.Fatalf("empty: %d %s", rec.Code, rec.Body)
	}
}

func TestWebhookRejects(t *testing.T) {
	e := newEnv(t)
	secret := map[string]string{webhookSecretKey: testSigningSecret}
	id := e.integration(TypeWebhook, "hook", true, map[string]any{}, secret)
	disabled := e.integration(TypeWebhook, "off", false, map[string]any{}, secret)
	poller := e.integration(TypeGenericHTTP, "poller", true, map[string]any{}, secret)
	body := `{"events":[{"id":"a","ip":"203.0.113.7","status":"active"}]}`
	now := time.Now()

	tests := []struct {
		name   string
		req    hookRequest
		status int
		code   string
	}{
		{"unknown integration", signed("00000000-0000-4000-8000-000000000000", body, now), 404, "not_found"},
		{"invalid id", signed("not-a-uuid", body, now), 404, "not_found"},
		{"disabled", signed(disabled, body, now), 404, "not_found"},
		{"not a webhook type", signed(poller, body, now), 404, "not_found"},
		{"missing signature", hookRequest{id: id, body: body, ts: strconv.FormatInt(now.Unix(), 10)}, 401, "unauthorized"},
		{"wrong signature", func() hookRequest {
			r := signed(id, body, now)
			r.body = strings.Replace(body, "active", "ended", 1)
			return r
		}(), 401, "unauthorized"},
		{"replayed after window", signed(id, body, now.Add(-6*time.Minute)), 401, "unauthorized"},
		{"timestamp in the future", signed(id, body, now.Add(6*time.Minute)), 401, "unauthorized"},
		{"malformed json", signed(id, `{"events":`, now), 400, "bad_request"},
		{"invalid event", signed(id, `{"events":[{"id":"a","ip":"999.0.0.1","status":"active"}]}`, now), 422, "validation_failed"},
		{"too large", signed(id, `{"events":[],"pad":"`+strings.Repeat("x", maxWebhookBody)+`"}`, now), 413, "payload_too_large"},
		{"not json", func() hookRequest { r := signed(id, body, now); r.contentType = "text/plain"; return r }(), 415, "bad_request"},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.req.ip = "198.51.100." + strconv.Itoa(i+1) // own rate-limit bucket
			rec := e.hook(tc.req)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), `"code":"`+tc.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			if tc.status == 404 && strings.Contains(rec.Body.String(), "integration") {
				t.Fatalf("404 reveals details: %s", rec.Body)
			}
		})
	}
	var n int
	e.scalar(&n, `SELECT count(*) FROM ddos_events`)
	if n != 0 {
		t.Fatalf("%d events stored by rejected requests", n)
	}
	if failed := authtest.CountAudit(t, e.pool, "ddos_event.ingest", false); failed != 4 {
		t.Fatalf("failed signature audits = %d, want 4", failed)
	}
	if e.scalar(&n, `SELECT count(*) FROM integrations WHERE status = 'ok' OR last_sync_at IS NOT NULL`); n != 0 {
		t.Fatalf("%d integrations marked healthy by rejected requests", n)
	}
}

func TestWebhookRateLimit(t *testing.T) {
	e := newEnv(t)
	unknown := "00000000-0000-4000-8000-000000000000"
	for i := 0; i < webhookRatePerMinute; i++ {
		if rec := e.hook(hookRequest{id: unknown, body: "{}", ip: "192.0.2.77"}); rec.Code != http.StatusNotFound {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	rec := e.hook(hookRequest{id: unknown, body: "{}", ip: "192.0.2.77"})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("over limit: %d %v", rec.Code, rec.Header())
	}
	// Other clients are not affected.
	if rec := e.hook(hookRequest{id: unknown, body: "{}", ip: "192.0.2.78"}); rec.Code != http.StatusNotFound {
		t.Fatalf("other client: %d", rec.Code)
	}
}
