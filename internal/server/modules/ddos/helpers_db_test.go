package ddos

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

// env is a migrated database with the module mounted like in production.
type env struct {
	t     *testing.T
	pool  *pgxpool.Pool
	deps  *core.Deps
	mod   *Module
	svc   *auth.Service
	api   http.Handler // /api/v1 (auth, CSRF, permissions)
	hooks http.Handler // root routes (webhook)
	bus   *busRecorder
}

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
	root := chi.NewRouter()
	root.Use(testClientIP)
	mod.RegisterRootRoutes(root)
	e := &env{t: t, pool: pool, deps: deps, mod: mod, svc: svc, api: authtest.NewRouter(svc, mod), hooks: root}
	e.bus = recordBus(t, deps.Bus)
	return e
}

// testClientIP mirrors authtest's client IP middleware for the root router.
func testClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get(authtest.ClientIPHeader)
		if raw == "" {
			raw = authtest.DefaultClientIP
		}
		if ip, err := netip.ParseAddr(raw); err == nil {
			r = r.WithContext(httpx.WithClientIP(r.Context(), ip))
		}
		next.ServeHTTP(w, r)
	})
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

// integration inserts an integration with encrypted secrets.
func (e *env) integration(typ, name string, enabled bool, config map[string]any, secretValues map[string]string) string {
	e.t.Helper()
	var id string
	e.scalar(&id, `INSERT INTO integrations (type, name, enabled, config) VALUES ($1, $2, $3, $4) RETURNING id::text`,
		typ, name, enabled, config)
	if len(secretValues) > 0 {
		enc, err := e.deps.Secrets.EncryptJSON(secretValues, integrationsapi.SecretAAD(id))
		if err != nil {
			e.t.Fatal(err)
		}
		e.exec(`UPDATE integrations SET secret_enc = $2 WHERE id = $1`, id, enc)
	}
	return id
}

func (e *env) instance(id string) *integrationsapi.Instance {
	e.t.Helper()
	inst, err := integrationsapi.LoadInstance(context.Background(), e.pool, e.deps.Secrets, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return inst
}

func (e *env) server(name string) string {
	e.t.Helper()
	var id string
	e.scalar(&id, `INSERT INTO assets (kind, name, status) VALUES ('server', $1, 'up') RETURNING id::text`, name)
	return id
}

func (e *env) ipAddress(addr, assetID string) {
	e.exec(`INSERT INTO ip_addresses (address, status, asset_id) VALUES ($1::inet, 'assigned', $2)`, addr, assetID)
}

func (e *env) subnet(cidr, routedTo string) {
	var routed *string
	if routedTo != "" {
		routed = &routedTo
	}
	e.exec(`INSERT INTO ip_subnets (cidr, routed_to_asset_id) VALUES ($1::cidr, $2)`, cidr, routed)
}

func (e *env) apply(integrationID string, b Batch) Result {
	e.t.Helper()
	res, err := e.mod.store.Apply(context.Background(), integrationID, b)
	if err != nil {
		e.t.Fatalf("apply: %v", err)
	}
	return res
}

// eventRow is the stored state of an event.
type eventRow struct {
	ID, Status, Vector string
	AssetID            *string
	PeakBps, PeakPps   *int64
	StartedAt          time.Time
	EndedAt            *time.Time
}

func (e *env) event(integrationID, externalID string) eventRow {
	e.t.Helper()
	var r eventRow
	e.scalarRow(`SELECT id::text, status, vector, asset_id::text, peak_bps, peak_pps, started_at, ended_at
		FROM ddos_events WHERE integration_id = $1 AND external_id = $2`, []any{integrationID, externalID},
		&r.ID, &r.Status, &r.Vector, &r.AssetID, &r.PeakBps, &r.PeakPps, &r.StartedAt, &r.EndedAt)
	return r
}

func (e *env) scalarRow(sql string, args []any, dst ...any) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(dst...); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
}

// protectedRows returns ip -> "mitigation/under_attack/asset".
func (e *env) protectedRows(integrationID string) map[string]string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `
		SELECT p.ip, p.mitigation, p.under_attack, COALESCE(p.asset_id::text, '')
		FROM ddos_protected_ips p WHERE integration_id = $1`, integrationID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var (
			p        netip.Prefix
			mit, ast string
			attacked bool
		)
		if err := rows.Scan(&p, &mit, &attacked, &ast); err != nil {
			e.t.Fatal(err)
		}
		flag := "calm"
		if attacked {
			flag = "attacked"
		}
		out[formatPrefix(p)] = mit + "/" + flag + "/" + ast
	}
	return out
}

// busRecorder collects ddos bus events.
type busRecorder struct {
	mu     sync.Mutex
	events []events.Event
	sub    *events.Subscription
}

func recordBus(t *testing.T, bus *events.Bus) *busRecorder {
	r := &busRecorder{sub: bus.Subscribe("test", 256, events.DDoSEventStarted, events.DDoSEventUpdated, events.DDoSEventEnded)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range r.sub.C {
			r.mu.Lock()
			r.events = append(r.events, ev)
			r.mu.Unlock()
		}
	}()
	t.Cleanup(func() { r.sub.Close(); <-done })
	return r
}

// take waits briefly for n events and returns "type:external_id" strings.
func (r *busRecorder) take(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		r.mu.Lock()
		got := len(r.events)
		r.mu.Unlock()
		if got >= n || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // let unexpected extra events arrive
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.events))
	for _, ev := range r.events {
		d, ok := ev.Data.(DDoSEvent)
		if !ok {
			t.Fatalf("event data is %T, want DDoSEvent", ev.Data)
		}
		out = append(out, ev.Type+":"+d.ExternalID)
	}
	r.events = nil
	return out
}

// jsonKeys returns the keys of a JSON object.
func jsonKeys(t *testing.T, raw json.RawMessage) map[string]bool {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func requireKeys(t *testing.T, raw json.RawMessage, keys ...string) {
	t.Helper()
	got := jsonKeys(t, raw)
	if len(got) != len(keys) {
		t.Fatalf("keys = %v, want exactly %v", got, keys)
	}
	for _, k := range keys {
		if !got[k] {
			t.Fatalf("missing key %q in %s", k, raw)
		}
	}
}
