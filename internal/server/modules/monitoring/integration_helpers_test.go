package monitoring

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
)

// harness is a migrated database, the module mounted like in production
// and a signed-in administrator.
type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	deps  *core.Deps
	mod   *Module
	h     http.Handler
	admin *authtest.Client
	me    *auth.Me
	svc   *auth.Service
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	svc, err := auth.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	mod.checkers = checkerSet{typeICMP: &fakeChecker{}, typeTCP: &fakeChecker{}, typeHTTP: &fakeChecker{}}
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, deps: deps, mod: mod, h: h, admin: admin, me: me, svc: svc}
}

// fakeChecker returns scripted outcomes (ok by default).
type fakeChecker struct {
	mu   sync.Mutex
	next []checkOutcome
}

func (f *fakeChecker) push(outs ...checkOutcome) {
	f.mu.Lock()
	f.next = append(f.next, outs...)
	f.mu.Unlock()
}

func (f *fakeChecker) Check(context.Context, checkSpec) checkOutcome {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.next) == 0 {
		return checkOutcome{OK: true, LatencyMS: ptr(12.5)}
	}
	out := f.next[0]
	f.next = f.next[1:]
	return out
}

func (h *harness) checker(typ string) *fakeChecker { return h.mod.checkers[typ].(*fakeChecker) }

func (h *harness) exec(sql string, args ...any) {
	h.t.Helper()
	if _, err := h.pool.Exec(context.Background(), sql, args...); err != nil {
		h.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (h *harness) scalar(dst any, sql string, args ...any) {
	h.t.Helper()
	if err := h.pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		h.t.Fatalf("query %q: %v", sql, err)
	}
}

// insertAsset creates an asset directly and returns its id.
func (h *harness) insertAsset(kind, name string, parentID *string, extra string, args ...any) string {
	h.t.Helper()
	var id string
	h.scalar(&id, `INSERT INTO assets (kind, name, parent_id) VALUES ($1, $2, $3) RETURNING id`, kind, name, parentID)
	if extra != "" {
		h.exec(`UPDATE assets SET `+extra+` WHERE id = $1`, append([]any{id}, args...)...)
	}
	return id
}

// insertAgent attaches an active agent last seen `ago` ago (nil = never).
func (h *harness) insertAgent(assetID string, ago *time.Duration) string {
	h.t.Helper()
	hash := make([]byte, 32)
	_, _ = rand.Read(hash)
	var seen *time.Time
	if ago != nil {
		s := time.Now().Add(-*ago)
		seen = &s
	}
	var id string
	h.scalar(&id, `INSERT INTO agents (asset_id, token_prefix, token_hash, report_interval_seconds, last_seen_at, version)
		VALUES ($1, 'ida_test', $2, 10, $3, '1.2.3') RETURNING id`, assetID, hash, seen)
	return id
}

// createMonitor creates a monitor through the API.
func (h *harness) createMonitor(body map[string]any) Monitor {
	h.t.Helper()
	var m Monitor
	h.admin.Do(http.MethodPost, "/api/v1/monitors", body).Expect(h.t, http.StatusCreated).JSON(h.t, &m)
	return m
}

// subscribe collects bus events of the given types.
func (h *harness) subscribe(types ...string) *events.Subscription {
	sub := h.deps.Bus.Subscribe("test", 256, types...)
	h.t.Cleanup(sub.Close)
	return sub
}

// drain returns the events received so far.
func drain(sub *events.Subscription) []events.Event {
	var out []events.Event
	for {
		select {
		case e := <-sub.C:
			out = append(out, e)
		case <-time.After(50 * time.Millisecond):
			return out
		}
	}
}

func assertExactKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if len(m) != len(keys) {
		t.Fatalf("%s has %d keys %v, want %v", what, len(m), keysOf(m), keys)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Fatalf("%s is missing %q (has %v)", what, k, keysOf(m))
		}
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

var monitorKeys = []string{"id", "asset", "name", "type", "target", "port", "interval_seconds", "timeout_ms",
	"failure_threshold", "http_method", "expected_status", "http_keyword", "verify_tls", "enabled", "status",
	"consecutive_failures", "last_checked_at", "last_latency_ms", "last_error", "status_changed_at",
	"uptime_24h", "uptime_7d", "created_at", "updated_at"}

func dur(d time.Duration) *time.Duration { return &d }
