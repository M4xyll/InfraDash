package users_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/modules/users"
)

type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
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
	mod, err := users.New(deps, svc)
	if err != nil {
		t.Fatal(err)
	}
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, svc: svc, h: h, admin: admin, me: me}
}

// createUser creates a user through the API and returns it.
func (h *harness) createUser(c *authtest.Client, username, roleName, password string) auth.User {
	h.t.Helper()
	var u auth.User
	c.Do(http.MethodPost, "/api/v1/users", map[string]any{
		"email": username + "@example.test", "username": username, "display_name": username,
		"password": password, "role_id": authtest.RoleID(h.t, h.pool, roleName),
	}).Expect(h.t, http.StatusCreated).JSON(h.t, &u)
	return u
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

// keysOf returns the JSON object keys of raw.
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

const userPassword = "Operator-Pass-2026"
