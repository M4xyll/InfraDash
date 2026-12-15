package notifications_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/modules/notifications"
	"github.com/infradash/infradash/internal/server/modules/users"
)

const (
	channelsPath   = "/api/v1/notifications/channels"
	signingSecret  = "integration-signing-secret-0123"
	viewerPassword = "Viewer-Pass-2026!"
)

type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	deps  *core.Deps
	mod   *notifications.Module
	h     http.Handler
	admin *authtest.Client
	me    *auth.Me
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	svc, err := auth.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	usersMod, err := users.New(deps, svc)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := notifications.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := authtest.NewRouter(svc, usersMod, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, deps: deps, mod: mod, h: h, admin: admin, me: me}
}

// login creates a user with roleName and returns a signed-in client.
func (h *harness) login(username, roleName string) *authtest.Client {
	h.t.Helper()
	h.admin.Do(http.MethodPost, "/api/v1/users", map[string]any{
		"email": username + "@example.test", "username": username, "display_name": username,
		"password": viewerPassword, "role_id": authtest.RoleID(h.t, h.pool, roleName),
	}).Expect(h.t, http.StatusCreated)
	c, _ := authtest.Login(h.t, h.h, username, viewerPassword)
	return c
}

func (h *harness) scalar(dst any, sql string, args ...any) {
	h.t.Helper()
	if err := h.pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		h.t.Fatalf("query %q: %v", sql, err)
	}
}

// createWebhook creates a webhook channel to url and returns it.
func (h *harness) createWebhook(name, url string, events []string) notifications.Channel {
	h.t.Helper()
	var ch notifications.Channel
	h.admin.Do(http.MethodPost, channelsPath, map[string]any{
		"name": name, "type": "webhook", "events": events,
		"secrets": map[string]string{"url": url, "signing_secret": signingSecret},
	}).Expect(h.t, http.StatusCreated).JSON(h.t, &ch)
	return ch
}

// received is one request captured by a receiver.
type received struct {
	Header http.Header
	Body   []byte
}

// receiver is an httptest webhook endpoint recording requests.
type receiver struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	got    chan received
}

func newReceiver(t *testing.T) *receiver {
	r := &receiver{status: http.StatusNoContent, got: make(chan received, 64)}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.got <- received{Header: req.Header.Clone(), Body: body}
		r.mu.Lock()
		status := r.status
		r.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *receiver) setStatus(s int) {
	r.mu.Lock()
	r.status = s
	r.mu.Unlock()
}

// next waits for the next request.
func (r *receiver) next(t *testing.T) received {
	t.Helper()
	select {
	case x := <-r.got:
		return x
	case <-time.After(10 * time.Second):
		t.Fatal("no request received")
	}
	return received{}
}

// none asserts that nothing arrives for d.
func (r *receiver) none(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case x := <-r.got:
		t.Fatalf("unexpected request: %s", x.Body)
	case <-time.After(d):
	}
}

// webhookBody is the generic webhook payload.
type webhookBody struct {
	Event    string          `json:"event"`
	Data     json.RawMessage `json:"data"`
	At       string          `json:"at"`
	Instance struct {
		Name string  `json:"name"`
		URL  *string `json:"url"`
	} `json:"instance"`
}

func decodeWebhook(t *testing.T, x received) webhookBody {
	t.Helper()
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write(x.Body)
	if want := "sha256=" + hex.EncodeToString(mac.Sum(nil)); x.Header.Get("X-InfraDash-Signature") != want {
		t.Fatalf("bad signature %q", x.Header.Get("X-InfraDash-Signature"))
	}
	var b webhookBody
	if err := json.Unmarshal(x.Body, &b); err != nil {
		t.Fatalf("payload %s: %v", x.Body, err)
	}
	if x.Header.Get("X-InfraDash-Event") != b.Event {
		t.Fatalf("event header %q vs %q", x.Header.Get("X-InfraDash-Event"), b.Event)
	}
	return b
}

func keysOf(t *testing.T, raw json.RawMessage) map[string]bool {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func assertExactKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) {
	t.Helper()
	got := keysOf(t, raw)
	if len(got) != len(keys) {
		t.Fatalf("%s keys %v, want %v", what, got, keys)
	}
	for _, k := range keys {
		if !got[k] {
			t.Fatalf("%s is missing %q (has %v)", what, k, got)
		}
	}
}
