package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/identity"
)

type testEnv struct {
	srv    *httptest.Server
	bus    *events.Bus
	module *Module
	cancel context.CancelFunc
}

// newTestEnv mounts the module like package app does: public routes, and
// private routes behind a fake authentication middleware.
func newTestEnv(t *testing.T, cfg *config.Config, p *identity.Principal) *testEnv {
	t.Helper()
	bus := events.NewBus(discardLogger())
	m, err := New(&core.Deps{Config: cfg, Bus: bus, Log: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		api.Group(m.RegisterPublicAPIRoutes)
		api.Group(func(priv chi.Router) {
			priv.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					next.ServeHTTP(w, req.WithContext(identity.WithPrincipal(req.Context(), p)))
				})
			})
			m.RegisterRoutes(priv)
		})
	})
	srv := httptest.NewServer(r)
	env := &testEnv{srv: srv, bus: bus, module: m, cancel: cancel}
	t.Cleanup(func() {
		cancel()
		dctx, dcancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer dcancel()
		_ = m.Drain(dctx)
		srv.Close()
	})
	return env
}

func (e *testEnv) ticket(t *testing.T) string {
	t.Helper()
	resp, err := http.Post(e.srv.URL+"/api/v1/realtime/ticket", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Ticket    string    `json:"ticket"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&body) != nil {
		t.Fatalf("ticket request failed: %d", resp.StatusCode)
	}
	if len(body.Ticket) != ticketLength || time.Until(body.ExpiresAt) > ticketTTL {
		t.Fatalf("unexpected ticket response %+v", body)
	}
	return body.Ticket
}

func (e *testEnv) dial(ctx context.Context, ticket, origin string) (*websocket.Conn, *http.Response, error) {
	u := "ws" + strings.TrimPrefix(e.srv.URL, "http") + WSPath + "?ticket=" + ticket
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	return websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: h})
}

func writeJSON(t *testing.T, ctx context.Context, c *websocket.Conn, v string) {
	t.Helper()
	if err := c.Write(ctx, websocket.MessageText, []byte(v)); err != nil {
		t.Fatal(err)
	}
}

func readJSON(t *testing.T, ctx context.Context, c *websocket.Conn) map[string]any {
	t.Helper()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid server message %q", b)
	}
	return m
}

func TestWebSocketEndToEnd(t *testing.T) {
	p := &identity.Principal{UserID: "u1", Username: "alice", Permissions: []string{identity.PermAssetsRead}, AuthMethod: identity.MethodSession}
	env := newTestEnv(t, &config.Config{}, p)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ticket := env.ticket(t)
	conn, _, err := env.dial(ctx, ticket, env.srv.URL) // same-origin browser
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	// metrics is not permitted for assets:read and must be ignored.
	writeJSON(t, ctx, conn, `{"type":"subscribe","topics":["status","metrics"]}`)
	writeJSON(t, ctx, conn, `{"type":"whatever"}`)
	writeJSON(t, ctx, conn, `{"type":"ping"}`)
	if m := readJSON(t, ctx, conn); m["type"] != "pong" {
		t.Fatalf("expected pong, got %v", m)
	}

	env.bus.Publish(events.MetricsLive, events.LiveMetrics{AssetID: "a1"})
	env.bus.Publish(events.AssetStatusChanged, events.AssetStatusChangedData{AssetID: "a1", From: "up", To: "down"})
	m := readJSON(t, ctx, conn)
	if m["type"] != "event" || m["topic"] != "status" || m["event"] != events.AssetStatusChanged {
		t.Fatalf("unexpected event %v", m)
	}

	// Tickets are single use.
	if _, resp, err := env.dial(ctx, ticket, ""); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reused ticket must be rejected with 401, got %v", resp)
	}

	// Shutdown closes the connection with 1001.
	env.cancel()
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			if websocket.CloseStatus(err) != websocket.StatusGoingAway {
				t.Fatalf("expected going away, got %v", err)
			}
			break
		}
	}
}

func TestWebSocketRejectsCrossOrigin(t *testing.T) {
	p := &identity.Principal{UserID: "u1", Permissions: []string{identity.PermAll}}
	env := newTestEnv(t, &config.Config{PublicURL: "https://dash.example.com"}, p)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ticket := env.ticket(t)
	if _, resp, err := env.dial(ctx, ticket, "https://evil.test"); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin handshake must be rejected with 403, got %v", resp)
	}
	// The trusted public origin is accepted even though the Host differs.
	conn, _, err := env.dial(ctx, env.ticket(t), "https://dash.example.com")
	if err != nil {
		t.Fatalf("public URL origin rejected: %v", err)
	}
	conn.CloseNow()
}

func TestWebSocketMissingTicket(t *testing.T) {
	env := newTestEnv(t, &config.Config{}, &identity.Principal{UserID: "u1"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, resp, err := env.dial(ctx, "", ""); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing ticket must be rejected with 401, got %v", resp)
	}
}
