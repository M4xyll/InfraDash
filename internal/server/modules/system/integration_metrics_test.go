package system

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/auth"
	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
)

// metricsHarness is a migrated database, the system module mounted like in
// production and a signed-in administrator.
type metricsHarness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	h     http.Handler
	admin *authtest.Client
}

func newMetricsHarness(t *testing.T) (*metricsHarness, string) {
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
	admin, _ := authtest.Bootstrap(t, h, svc)
	return &metricsHarness{t: t, pool: pool, h: h, admin: admin}, deps.Config.Version
}

// exec runs a statement directly, failing the test on error.
func (h *metricsHarness) exec(sql string, args ...any) {
	h.t.Helper()
	if _, err := h.pool.Exec(context.Background(), sql, args...); err != nil {
		h.t.Fatalf("exec %q: %v", sql, err)
	}
}

func TestMetrics(t *testing.T) {
	hh, version := newMetricsHarness(t)

	// Two assets, one monitor up (with a latency) and one down (with
	// consecutive failures). No agent rows: the agents gauge must still be
	// declared, just without samples.
	hh.exec(`INSERT INTO assets (kind, name) VALUES ('server', 'srv-1')`)
	hh.exec(`INSERT INTO assets (kind, name) VALUES ('server', 'srv-2')`)
	hh.exec(`INSERT INTO monitors (asset_id, name, type, target, status, last_latency_ms, consecutive_failures)
		SELECT a.id, 'web', 'http', 'https://a.example.com', 'up', 12.5, 0
		FROM assets a WHERE a.name = 'srv-1'`)
	hh.exec(`INSERT INTO monitors (asset_id, name, type, target, status, consecutive_failures)
		SELECT a.id, 'db', 'tcp', '10.0.0.1:5432', 'down', 3
		FROM assets a WHERE a.name = 'srv-2'`)

	res := hh.admin.Do(http.MethodGet, "/api/v1/metrics", nil).Expect(hh.t, http.StatusOK)
	body := string(res.Body)
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", ct)
	}
	for _, want := range []string{
		`infradash_build_info{version="` + version + `"}`,
		`infradash_assets{status="`,
		`infradash_monitors{status="up"} 1`,
		`infradash_monitors{status="down"} 1`,
		`# HELP infradash_agents`,
		`infradash_monitor_up{monitor_id="`,
		`monitor="web",type="http",asset="srv-1"} 1`,
		`infradash_monitor_up{monitor_id="`,
		`monitor="db",type="tcp",asset="srv-2"} 0`,
		`infradash_monitor_latency_milliseconds`,
		` 12.5`,
		`infradash_monitor_consecutive_failures`,
		` 3`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "NaN") {
		t.Fatal("metrics output contains NaN")
	}
}

// TestMetricsRequiresAuth checks the route is authenticated: an anonymous
// request must not reach the handler.
func TestMetricsRequiresAuth(t *testing.T) {
	hh, _ := newMetricsHarness(t)
	res := authtest.NewClient(t, hh.h).Do(http.MethodGet, "/api/v1/metrics", nil)
	if res.Status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /metrics = %d, want 401", res.Status)
	}
}
