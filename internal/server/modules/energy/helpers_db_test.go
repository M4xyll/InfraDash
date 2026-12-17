package energy

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/auth"
	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

// env is a migrated database with the module mounted like in production.
type env struct {
	t     *testing.T
	pool  *pgxpool.Pool
	deps  *core.Deps
	mod   *Module
	api   http.Handler
	admin *authtest.Client
	me    *auth.Me
	now   time.Time
}

// newEnv builds the module with the energy feature switched on and a fixed
// clock (2026-04-16 12:00 UTC: half of April elapsed).
func newEnv(t *testing.T) *env {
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
	e := &env{t: t, pool: pool, deps: deps, mod: mod, now: at("2026-04-16T00:00:00Z")}
	mod.now = func() time.Time { return e.now }
	e.api = authtest.NewRouter(svc, mod)
	e.admin, e.me = authtest.Bootstrap(t, e.api, svc)
	e.setFeature(true)
	return e
}

func (e *env) setFeature(on bool) {
	e.t.Helper()
	if err := e.deps.Settings.Set(context.Background(), settings.FeatureEnergy, on); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *env) scalar(dst any, sql string, args ...any) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
}

func (e *env) location(name string) string {
	e.t.Helper()
	var id string
	e.scalar(&id, `INSERT INTO locations (name) VALUES ($1) RETURNING id`, name)
	return id
}

func (e *env) asset(kind, name string, locationID *string, parentID *string) string {
	e.t.Helper()
	var id string
	e.scalar(&id, `INSERT INTO assets (kind, name, location_id, parent_id, status) VALUES ($1, $2, $3, $4, 'up') RETURNING id`,
		kind, name, locationID, parentID)
	return id
}

// call performs a request as the admin and checks the status.
func (e *env) call(method, path string, body any, status int) *authtest.Response {
	e.t.Helper()
	return e.admin.Do(method, path, body).Expect(e.t, status)
}

func decode[T any](t *testing.T, r *authtest.Response) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.Body, &v); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
	return v
}

// errorDetails returns the validation details of an error response.
func errorDetails(t *testing.T, r *authtest.Response) map[string]string {
	t.Helper()
	var body struct {
		Error struct {
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatal(err)
	}
	return body.Error.Details
}

func countAudit(t *testing.T, pool *pgxpool.Pool, action string) int {
	return authtest.CountAudit(t, pool, action, true)
}
