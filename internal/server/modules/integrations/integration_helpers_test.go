package integrations_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/internal/server/modules/integrations"
)

const (
	userPassword = "Operator-Pass-2026"
	pveSecret    = "0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10"
	fakeAPIKey   = "fake-api-key-0123456789"
)

// fakeProvider provides two extra integration types whose runners are
// controlled by the test.
type fakeProvider struct {
	syncCalls atomic.Int64
	testCalls atomic.Int64
	mu        sync.Mutex
	gate      chan struct{} // when set, Sync blocks until it is closed
	fail      bool          // runners fail with an error quoting the secret
}

func (p *fakeProvider) setGate(g chan struct{}) { p.mu.Lock(); p.gate = g; p.mu.Unlock() }
func (p *fakeProvider) setFail(f bool)          { p.mu.Lock(); p.fail = f; p.mu.Unlock() }

func (p *fakeProvider) state() (chan struct{}, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.gate, p.fail
}

func (p *fakeProvider) defs() []integrationsapi.TypeDef {
	newRunner := func(inst *integrationsapi.Instance) (integrationsapi.Runner, error) {
		return &fakeRunner{p: p, inst: inst}, nil
	}
	return []integrationsapi.TypeDef{
		{
			Type: "fake_sync", Category: integrationsapi.CategoryHypervisor, Name: "Fake sync",
			Description: "test type", SupportsSync: true, New: newRunner,
			Fields: []integrationsapi.Field{
				{Key: "endpoint", Label: "Endpoint", Type: integrationsapi.FieldURL, Required: true},
				{Key: "api_key", Label: "API key", Type: integrationsapi.FieldPassword, Required: true},
				{Key: "mode", Label: "Mode", Type: integrationsapi.FieldSelect, Default: "a",
					Options: []integrationsapi.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}},
				{Key: "labels", Label: "Labels", Type: integrationsapi.FieldStringList},
			},
		},
		{
			Type: "ddos_fakehook", Category: integrationsapi.CategoryDDoS, Name: "Fake webhook",
			Description: "test type", SupportsWebhook: true, New: newRunner,
			Fields: []integrationsapi.Field{
				{Key: "signing_secret", Label: "Signing secret", Type: integrationsapi.FieldPassword, Required: true},
			},
		},
	}
}

type fakeRunner struct {
	p    *fakeProvider
	inst *integrationsapi.Instance
}

func (r *fakeRunner) err() error {
	if _, fail := r.p.state(); fail {
		for _, s := range r.inst.Secrets {
			return fmt.Errorf("upstream rejected credential %s\nretry later", s)
		}
		return fmt.Errorf("upstream failed")
	}
	return nil
}

func (r *fakeRunner) Test(context.Context) (apitypes.OKMessage, error) {
	r.p.testCalls.Add(1)
	if err := r.err(); err != nil {
		return apitypes.OKMessage{}, err
	}
	return apitypes.OKMessage{OK: true, Message: "fake ok", Details: map[string]any{"echo": r.inst.Secrets}}, nil
}

func (r *fakeRunner) Sync(ctx context.Context) (apitypes.OKMessage, error) {
	r.p.syncCalls.Add(1)
	if gate, _ := r.p.state(); gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return apitypes.OKMessage{}, ctx.Err()
		}
	}
	if err := r.err(); err != nil {
		return apitypes.OKMessage{}, err
	}
	return apitypes.OKMessage{OK: true, Message: "synced"}, nil
}

type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	deps  *core.Deps
	svc   *auth.Service
	mod   *integrations.Module
	fake  *fakeProvider
	h     http.Handler
	admin *authtest.Client
	me    *auth.Me
}

// newHarness builds the module behind the production-like router; start
// launches the scheduler (stopped at the end of the test).
func newHarness(t *testing.T, start bool) *harness {
	t.Helper()
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	svc, err := auth.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeProvider{}
	mod, err := integrations.New(deps, fake.defs()...)
	if err != nil {
		t.Fatal(err)
	}
	if start {
		ctx, cancel := context.WithCancel(context.Background())
		if err := mod.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cancel(); mod.WaitIdle() })
	} else {
		t.Cleanup(mod.WaitIdle)
	}
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, deps: deps, svc: svc, mod: mod, fake: fake, h: h, admin: admin, me: me}
}

// login creates a user with the given role and signs it in.
func (h *harness) login(username, role string) *authtest.Client {
	h.t.Helper()
	hash, err := h.svc.HashPassword(context.Background(), userPassword)
	if err != nil {
		h.t.Fatal(err)
	}
	h.exec(`INSERT INTO users (email, username, display_name, password_hash, role_id) VALUES ($1, $2, $2, $3, $4)`,
		username+"@example.test", username, hash, authtest.RoleID(h.t, h.pool, role))
	c, _ := authtest.Login(h.t, h.h, username, userPassword)
	return c
}

func (h *harness) create(body map[string]any) integrations.Integration {
	h.t.Helper()
	var it integrations.Integration
	h.admin.Do(http.MethodPost, "/api/v1/integrations", body).Expect(h.t, http.StatusCreated).JSON(h.t, &it)
	return it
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

func (h *harness) status(id string) (status, lastError string, synced bool) {
	h.t.Helper()
	h.scalar(&status, `SELECT status FROM integrations WHERE id = $1`, id)
	h.scalar(&lastError, `SELECT last_error FROM integrations WHERE id = $1`, id)
	h.scalar(&synced, `SELECT last_sync_at IS NOT NULL FROM integrations WHERE id = $1`, id)
	return status, lastError, synced
}

func proxmoxBody(name string) map[string]any {
	return map[string]any{
		"type": "proxmox", "name": name,
		"config":  map[string]any{"base_url": "https://pve.example.com:8006", "token_id": "infradash@pve!dashboard"},
		"secrets": map[string]any{"token_secret": pveSecret},
	}
}

func fakeSyncBody(name string) map[string]any {
	return map[string]any{
		"type": "fake_sync", "name": name, "sync_interval_seconds": 15,
		"config":  map[string]any{"endpoint": "https://api.example.com"},
		"secrets": map[string]any{"api_key": fakeAPIKey},
	}
}

func assertExactKeys(t *testing.T, what string, raw []byte, keys ...string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != len(keys) {
		t.Fatalf("%s has keys %v, want %v", what, mapKeys(m), keys)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Fatalf("%s is missing %q (has %v)", what, k, mapKeys(m))
		}
	}
}

func mapKeys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

var integrationKeys = []string{"id", "type", "name", "config", "secret_fields_set", "enabled", "sync_interval_seconds",
	"status", "last_sync_at", "last_error", "webhook_url", "created_at", "updated_at"}
