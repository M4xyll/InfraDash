package views_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/modules/views"
)

// harness mounts the views module behind the production-like test router.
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
	mod, err := views.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, deps: deps, svc: svc, h: h, admin: admin, me: me}
}

const viewerPassword = "Viewer-Pass-2026!"

// viewer creates a user with the system viewer role and signs it in
// (cookie session + CSRF, like the browser).
func (h *harness) viewer() *authtest.Client {
	h.t.Helper()
	hash, err := h.svc.HashPassword(context.Background(), viewerPassword)
	if err != nil {
		h.t.Fatal(err)
	}
	h.exec(`INSERT INTO users (email, username, display_name, password_hash, role_id)
		VALUES ('viewer@example.test', 'viewer', 'Viewer', $1, $2)`, hash, authtest.RoleID(h.t, h.pool, "viewer"))
	c, _ := authtest.Login(h.t, h.h, "viewer", viewerPassword)
	return c
}

// tokenClient returns a bearer client whose token holds perms.
func (h *harness) tokenClient(kind string, perms ...string) *authtest.Client {
	h.t.Helper()
	secret := authtest.InsertAPIToken(h.t, h.pool, h.me.User.ID, kind, perms)
	return &authtest.Client{T: h.t, Handler: h.h, Bearer: secret}
}

func (h *harness) exec(sql string, args ...any) {
	h.t.Helper()
	if _, err := h.pool.Exec(context.Background(), sql, args...); err != nil {
		h.t.Fatalf("exec %q: %v", sql, err)
	}
}

// id runs an INSERT ... RETURNING id and returns the id.
func (h *harness) id(sql string, args ...any) string {
	h.t.Helper()
	var id string
	if err := h.pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		h.t.Fatalf("insert %q: %v", sql, err)
	}
	return id
}

func (h *harness) location(name string) string {
	return h.id(`INSERT INTO locations (name, kind, city, country_code) VALUES ($1, 'datacenter', 'Paris', 'FR') RETURNING id`, name)
}

// asset inserts an asset; parent and location may be "".
func (h *harness) asset(kind, name, status, parent, location string) string {
	return h.id(`INSERT INTO assets (kind, name, status, parent_id, location_id, status_changed_at)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, NULLIF($5, '')::uuid, now()) RETURNING id`,
		kind, name, status, parent, location)
}

// agent attaches an agent to an asset, online when lastSeenSecondsAgo is small.
func (h *harness) agent(assetID string, lastSeenSecondsAgo int) {
	h.t.Helper()
	h.exec(`INSERT INTO agents (asset_id, token_prefix, token_hash, last_seen_at)
		VALUES ($1::uuid, 'ida_x', decode(md5($1::text), 'hex'), now() - make_interval(secs => $2))`,
		assetID, lastSeenSecondsAgo)
}

// keysOf returns the JSON object keys of raw.
func keysOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not an object: %s", raw)
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func assertExactKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) {
	t.Helper()
	got := keysOf(t, raw)
	want := slices.Clone(keys)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("%s keys = %v, want %v", what, got, want)
	}
}

// field extracts a member of a JSON object.
func field(t *testing.T, raw json.RawMessage, name string) json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not an object: %s", raw)
	}
	v, ok := m[name]
	if !ok {
		t.Fatalf("missing %q in %s", name, raw)
	}
	return v
}
