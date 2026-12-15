package auth_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
)

// harness is a migrated database, the auth service and an app-like router.
type harness struct {
	t    *testing.T
	pool *pgxpool.Pool
	deps *core.Deps
	svc  *auth.Service
	h    http.Handler
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	svc, err := auth.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, pool: pool, deps: deps, svc: svc, h: authtest.NewRouter(svc)}
}

func (h *harness) client() *authtest.Client { return authtest.NewClient(h.t, h.h) }

// bootstrap runs setup and returns the admin client and Me.
func (h *harness) bootstrap() (*authtest.Client, *auth.Me) {
	return authtest.Bootstrap(h.t, h.h, h.svc)
}

// exec runs SQL directly (test fixtures).
func (h *harness) exec(sql string, args ...any) {
	h.t.Helper()
	if _, err := h.pool.Exec(context.Background(), sql, args...); err != nil {
		h.t.Fatalf("exec %q: %v", sql, err)
	}
}

// scalar runs a single-value query.
func (h *harness) scalar(dst any, sql string, args ...any) {
	h.t.Helper()
	if err := h.pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		h.t.Fatalf("query %q: %v", sql, err)
	}
}

func login(c *authtest.Client, loginName, password string) *authtest.Response {
	return c.Do(http.MethodPost, "/api/v1/auth/login", map[string]string{"login": loginName, "password": password})
}
