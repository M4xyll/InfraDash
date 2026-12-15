package inventory

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
)

// harness is a migrated database, the module mounted like in production and
// a signed-in administrator.
type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	deps  *core.Deps
	mod   *Module
	svc   *auth.Service
	h     http.Handler
	admin *authtest.Client
	me    *auth.Me
	sub   *events.Subscription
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
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	sub := deps.Bus.Subscribe("inventory-test", 1024, events.AssetCreated, events.AssetUpdated, events.AssetDeleted)
	t.Cleanup(sub.Close)
	return &harness{t: t, pool: pool, deps: deps, mod: mod, svc: svc, h: h, admin: admin, me: me, sub: sub}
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

// viewer creates a user holding the built-in viewer role and signs it in.
func (h *harness) viewer() *authtest.Client {
	h.t.Helper()
	const password = "Viewer-Pass-2026!"
	hash, err := h.svc.HashPassword(context.Background(), password)
	if err != nil {
		h.t.Fatal(err)
	}
	h.exec(`INSERT INTO users (email, username, display_name, password_hash, role_id)
		VALUES ('viewer@example.test', 'viewer', 'Viewer', $1, $2)`, hash, authtest.RoleID(h.t, h.pool, "viewer"))
	c, _ := authtest.Login(h.t, h.h, "viewer", password)
	return c
}

// createLocation creates a location through the API.
func (h *harness) createLocation(name string) Location {
	h.t.Helper()
	var l Location
	h.admin.Do(http.MethodPost, "/api/v1/locations", map[string]any{"name": name, "kind": "datacenter"}).
		Expect(h.t, http.StatusCreated).JSON(h.t, &l)
	return l
}

// createAsset creates an asset through the API and returns its detail.
func (h *harness) createAsset(body map[string]any) AssetDetail {
	h.t.Helper()
	var a AssetDetail
	h.admin.Do(http.MethodPost, "/api/v1/assets", body).Expect(h.t, http.StatusCreated).JSON(h.t, &a)
	return a
}

func (h *harness) getAsset(id string) AssetDetail {
	h.t.Helper()
	var a AssetDetail
	h.admin.Do(http.MethodGet, "/api/v1/assets/"+id, nil).Expect(h.t, http.StatusOK).JSON(h.t, &a)
	return a
}

func (h *harness) patchAsset(id string, body any, status int) *authtest.Response {
	h.t.Helper()
	return h.admin.Do(http.MethodPatch, "/api/v1/assets/"+id, body).Expect(h.t, status)
}

// listIDs runs GET /assets with query and returns the ids and total.
func (h *harness) listIDs(query string) ([]string, int) {
	h.t.Helper()
	var out struct {
		Items []Asset `json:"items"`
		Total int     `json:"total"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/assets"+query, nil).Expect(h.t, http.StatusOK).JSON(h.t, &out)
	ids := make([]string, 0, len(out.Items))
	for _, a := range out.Items {
		ids = append(ids, a.ID)
	}
	return ids, out.Total
}

// drainEvents returns the inventory events published so far (publishing is
// synchronous, so they are already buffered).
func (h *harness) drainEvents() []events.Event {
	var out []events.Event
	for {
		select {
		case e := <-h.sub.C:
			out = append(out, e)
		default:
			return out
		}
	}
}

// fieldError returns error.details[field] of a 422 response.
func fieldError(t *testing.T, r *authtest.Response, field string) string {
	t.Helper()
	var e struct {
		Error struct {
			Code    string            `json:"code"`
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	r.JSON(t, &e)
	if e.Error.Code != "validation_failed" {
		t.Fatalf("expected validation_failed, got %s", r.Body)
	}
	return e.Error.Details[field]
}

// assertExactKeys checks that the JSON object raw has exactly keys.
func assertExactKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if len(m) != len(keys) {
		got := make([]string, 0, len(m))
		for k := range m {
			got = append(got, k)
		}
		t.Fatalf("%s has keys %v, want %v", what, got, keys)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Fatalf("%s is missing %q", what, k)
		}
	}
	return m
}

func ids(items ...AssetDetail) []string {
	out := make([]string, 0, len(items))
	for _, a := range items {
		out = append(out, a.ID)
	}
	return out
}
