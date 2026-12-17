// Package ddos implements anti-DDoS monitoring (docs/api.md §8): the
// provider integration types (OVH API, generic HTTP polling, signed inbound
// webhook), the event store shared by all providers, the inbound webhook
// endpoint and the read API (summary, events, protected IPs).
//
// The integrations module owns integration CRUD, encrypted credentials and
// the sync scheduler; it receives TypeDefs() and calls the runners' Test and
// Sync. This module owns the rows of ddos_events and ddos_protected_ips.
package ddos

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
	"github.com/M4xyll/InfraDash/internal/server/ratelimit"
	"github.com/M4xyll/InfraDash/internal/server/secrets"
)

// Integration types provided by this package.
const (
	TypeOVH         = "ddos_ovh"
	TypeGenericHTTP = "ddos_generic_http"
	TypeWebhook     = "ddos_webhook"
)

// ProviderTypes lists the integration types of the anti-DDoS category.
func ProviderTypes() []string { return []string{TypeOVH, TypeGenericHTTP, TypeWebhook} }

// webhookRatePerMinute is the per-client-IP budget of the inbound webhook.
const webhookRatePerMinute = 60

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// Module is the anti-DDoS module.
type Module struct {
	db      *pgxpool.Pool
	secrets *secrets.Box
	audit   auditLogger
	log     *slog.Logger
	// settings holds the module switch (features.DDoS).
	settings features.Reader
	store    *Store
	hooks    *ratelimit.Limiter
	now      func() time.Time
	ovh      *ovhState
	// genericHTTP reaches user-configured URLs (no proxy, dial checks);
	// ovhHTTP reaches the fixed OVH endpoints (environment proxy allowed).
	genericHTTP *http.Client
	ovhHTTP     *http.Client
	// ovhBaseURLs maps the endpoint option to the API base URL (tests point
	// it to a local server).
	ovhBaseURLs map[string]string
}

var (
	_ core.Module     = (*Module)(nil)
	_ core.RootRoutes = (*Module)(nil)
	_ core.Starter    = (*Module)(nil)
)

// New creates the module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Secrets == nil || d.Bus == nil || d.Settings == nil {
		return nil, errors.New("ddos: missing dependencies (DB, Audit, Secrets, Bus and Settings are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	m := &Module{
		db:          d.DB,
		secrets:     d.Secrets,
		audit:       d.Audit,
		log:         log,
		settings:    d.Settings,
		hooks:       ratelimit.PerMinute(webhookRatePerMinute),
		now:         time.Now,
		ovh:         newOVHState(),
		genericHTTP: newProviderClient(false),
		ovhHTTP:     newProviderClient(true),
		ovhBaseURLs: defaultOVHEndpoints(),
	}
	m.store = &Store{db: d.DB, bus: d.Bus, log: log, now: func() time.Time { return m.now() }}
	return m, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "ddos" }

// Store returns the event store (shared by the providers of this package).
func (m *Module) Store() *Store { return m.store }

// TypeDefs returns the anti-DDoS integration types, to be registered by the
// integrations module.
func (m *Module) TypeDefs() []integrationsapi.TypeDef {
	return []integrationsapi.TypeDef{m.ovhTypeDef(), m.genericTypeDef(), m.webhookTypeDef()}
}

// Start implements core.Starter: it evicts idle webhook rate-limit buckets
// until ctx is cancelled.
func (m *Module) Start(ctx context.Context) error {
	go func() {
		defer func() {
			if p := recover(); p != nil {
				m.log.Error("ddos: rate limiter janitor panicked", "panic", p, "stack", string(debug.Stack()))
			}
		}()
		m.hooks.Run(ctx, 10*time.Minute)
	}()
	return nil
}
