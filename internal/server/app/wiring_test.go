package app

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

// newTestApp builds the real application (every registered module) on a
// fresh database.
func newTestApp(t *testing.T) *App {
	t.Helper()
	pool := authtest.NewDB(t) // skips without INFRADASH_TEST_DATABASE_URL
	dsn, err := url.Parse(os.Getenv(authtest.EnvDatabaseURL))
	if err != nil || dsn.Scheme == "" {
		t.Skipf("%s must be a URL for this test", authtest.EnvDatabaseURL)
	}
	dsn.Path = "/" + pool.Config().ConnConfig.Database
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	cfg := &config.Config{
		DatabaseURL: dsn.String(), SecretKey: key, Listen: "127.0.0.1:0",
		InsecureCookies: true, DistDir: t.TempDir(), Version: "test",
	}
	a, err := New(t.Context(), cfg, authtest.DiscardLogger())
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	t.Cleanup(a.Close) // before the database is dropped (cleanups run LIFO)
	return a
}

// TestEveryModuleIsWired builds the whole server and checks that each
// feature module is registered, mounted and startable exactly once.
func TestEveryModuleIsWired(t *testing.T) {
	a := newTestApp(t)

	names := make([]string, 0, len(a.modules))
	for _, m := range a.modules {
		names = append(names, m.Name())
	}
	for _, want := range []string{"auth", "users", "auditlog", "settings", "system", "realtime", "inventory", "ipam",
		"storage", "telemetry", "monitoring", "notifications", "ddos", "integrations", "views"} {
		if !slices.Contains(names, want) {
			t.Errorf("module %q is not registered (have %v)", want, names)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := a.startModules(ctx); err != nil {
		t.Fatalf("start modules: %v", err)
	}

	h := a.Handler()
	anon := authtest.NewClient(t, h)
	// Authenticated routes of every feature module exist (401, never 404).
	for _, p := range []string{"/assets", "/locations", "/ipam/summary", "/storage/summary", "/backups/targets",
		"/agents", "/metrics/live", "/bandwidth/summary", "/monitors", "/status/summary",
		"/notifications/channels", "/integrations", "/ddos/summary", "/topology/graph", "/overview"} {
		if res := anon.Do(http.MethodGet, "/api/v1"+p, nil); res.Status != http.StatusUnauthorized {
			t.Errorf("GET %s: %d %s", p, res.Status, res.Body)
		}
	}
	// Root routes: agent API (telemetry) and inbound webhooks (ddos).
	anon.Do(http.MethodGet, "/api/agent/v1/version", nil).Expect(t, http.StatusOK)
	if res := anon.Do(http.MethodPost, "/api/hooks/ddos/00000000-0000-4000-8000-000000000000", "x"); res.Status == http.StatusMethodNotAllowed || res.ErrorCode() == "" {
		t.Errorf("ddos webhook route: %d %s", res.Status, res.Body)
	}

	// The ddos module's provider types reach the integrations registry.
	admin, _ := authtest.Bootstrap(t, h, a.auth)
	var types struct {
		Items []struct {
			Type string `json:"type"`
		} `json:"items"`
	}
	admin.Do(http.MethodGet, "/api/v1/integrations/types", nil).Expect(t, http.StatusOK).JSON(t, &types)
	var got []string
	for _, it := range types.Items {
		got = append(got, it.Type)
	}
	if strings.Join(got, ",") != "proxmox,ddos_ovh,ddos_generic_http,ddos_webhook" {
		t.Errorf("integration types = %v", got)
	}
}

// providerModule contributes integration types (like the ddos module).
type providerModule struct{ fakeModule }

func (providerModule) TypeDefs() []integrationsapi.TypeDef { return nil }

var _ integrationTypeProvider = providerModule{}

func TestIntegrationTypeProviderOrder(t *testing.T) {
	k := &kernel{}
	if err := collectIntegrationTypes(k, "ddos", providerModule{}); err != nil {
		t.Fatal(err)
	}
	k.integrationsBuilt = true
	if err := collectIntegrationTypes(k, "late", providerModule{}); err == nil {
		t.Fatal("a provider registered after integrations must be refused")
	}
	if err := collectIntegrationTypes(k, "plain", core.Module(fakeModule{})); err != nil {
		t.Fatalf("a plain module is not a provider: %v", err)
	}
}
