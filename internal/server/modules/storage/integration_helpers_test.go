package storage_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/modules/storage"
)

type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	deps  *core.Deps
	svc   *auth.Service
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
	mod, err := storage.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, deps: deps, svc: svc, h: h, admin: admin, me: me}
}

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

func (h *harness) insertLocation(name string) string {
	h.t.Helper()
	var id string
	h.scalar(&id, `INSERT INTO locations (name) VALUES ($1) RETURNING id`, name)
	return id
}

// insertServer inserts a server asset (inventory is another module: rows
// are created directly).
func (h *harness) insertServer(name string, locationID *string) string {
	h.t.Helper()
	var id string
	h.scalar(&id, `INSERT INTO assets (kind, name, location_id, status) VALUES ('server', $1, $2, 'up') RETURNING id`,
		name, locationID)
	return id
}

// viewer signs in a user holding the system viewer role.
func (h *harness) viewer() *authtest.Client {
	h.t.Helper()
	hash, err := h.svc.HashPassword(context.Background(), viewerPassword)
	if err != nil {
		h.t.Fatal(err)
	}
	h.exec(`INSERT INTO users (email, username, display_name, password_hash, role_id)
	        VALUES ('viewer@example.test', 'viewer', 'Viewer', $1, $2)`,
		hash, authtest.RoleID(h.t, h.pool, "viewer"))
	c, _ := authtest.Login(h.t, h.h, "viewer", viewerPassword)
	return c
}

// tokenClient returns a bearer client whose token holds perms.
func (h *harness) tokenClient(perms ...string) *authtest.Client {
	h.t.Helper()
	secret := authtest.InsertAPIToken(h.t, h.pool, h.me.User.ID, "api", perms)
	return &authtest.Client{T: h.t, Handler: h.h, Bearer: secret}
}

func (h *harness) expectAudit(counts map[string]int) {
	h.t.Helper()
	for action, n := range counts {
		if got := authtest.CountAudit(h.t, h.pool, action, true); got != n {
			h.t.Errorf("%s audited %d times, want %d", action, got, n)
		}
	}
}

// receive waits for one event on sub.
func receive(t *testing.T, sub *events.Subscription) events.Event {
	t.Helper()
	select {
	case ev := <-sub.C:
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("no event received")
		return events.Event{}
	}
}

// expectNoEvent fails when sub holds an event.
func expectNoEvent(t *testing.T, sub *events.Subscription) {
	t.Helper()
	select {
	case ev := <-sub.C:
		t.Fatalf("unexpected event %+v", ev)
	default:
	}
}

func assertExactKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != len(keys) {
		t.Fatalf("%s has keys %v, want %v", what, keysOf(m), keys)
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

// rawField returns the raw JSON of one top-level field.
func rawField(t *testing.T, body []byte, field string) string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	return string(m[field])
}

// errorDetails returns error.details of an error response.
func errorDetails(t *testing.T, res *authtest.Response) map[string]string {
	t.Helper()
	var e struct {
		Error struct {
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	res.JSON(t, &e)
	return e.Error.Details
}

const viewerPassword = "Viewer-Pass-2026!"

const gib = int64(1) << 30
