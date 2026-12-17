// Package integrations implements the integrations module (docs/api.md §8):
// the registry of integration types (built-in "proxmox" plus the types given
// to New, e.g. the anti-DDoS providers), CRUD with encrypted credentials,
// test/sync endpoints and the background sync scheduler. It also contains
// the agentless Proxmox integration, which reconciles a cluster's nodes,
// guests and storage into the inventory through the discovery package.
//
// Secrets are only ever accepted in the "secrets" member of requests, stored
// encrypted with an AAD binding them to their row, never returned (only
// secret_fields_set), and redacted from every message the module stores or
// returns.
package integrations

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/config"
	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/discovery"
	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
	"github.com/M4xyll/InfraDash/internal/server/secrets"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

// maxConcurrentSyncs bounds the syncs running at the same time (each one may
// write a whole cluster's inventory).
const maxConcurrentSyncs = 4

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// Module is the integrations module.
type Module struct {
	pool     *pgxpool.Pool
	repo     *repository
	box      *secrets.Box
	audit    auditLogger
	cfg      *config.Config
	settings *settings.Store
	log      *slog.Logger
	reg      *registry
	pve      *proxmoxEnv
	flights  *flightGroup
	sched    *scheduler
	slots    chan struct{}

	// base is the context of background runs: the Start context once the
	// module is started, so that syncs stop with the server.
	baseMu sync.RWMutex
	base   context.Context
}

var (
	_ core.Module  = (*Module)(nil)
	_ core.Starter = (*Module)(nil)
)

// New creates the integrations module with the built-in "proxmox" type and
// the extra integration types provided by other packages (e.g. the ddos
// module's TypeDefs). An invalid or duplicate type definition is an error.
func New(d *core.Deps, extra ...integrationsapi.TypeDef) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Secrets == nil || d.Config == nil || d.Settings == nil {
		return nil, errors.New("integrations: missing dependencies (DB, Audit, Secrets, Config and Settings are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	repo := &repository{db: d.DB}
	m := &Module{
		pool: d.DB, repo: repo, box: d.Secrets, audit: d.Audit, cfg: d.Config, settings: d.Settings, log: log,
		flights: newFlightGroup(),
		slots:   make(chan struct{}, maxConcurrentSyncs),
		base:    context.Background(),
	}
	m.pve = &proxmoxEnv{sink: discovery.New(d), hasAgent: repo.assetHasActiveAgent, rates: newRateTrackers(), log: log}
	reg, err := newRegistry([]typeEntry{proxmoxTypeEntry(m.pve)}, extra)
	if err != nil {
		return nil, err
	}
	reg.available = func(category string) bool {
		return features.IntegrationCategoryEnabled(d.Settings, category)
	}
	m.reg = reg
	m.sched = newScheduler(m.loadSchedule, m.triggerSync, log)
	return m, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "integrations" }

// Start implements core.Starter: it launches the sync scheduler, which stops
// (with the syncs it started) when ctx is cancelled.
func (m *Module) Start(ctx context.Context) error {
	m.baseMu.Lock()
	m.base = ctx
	m.baseMu.Unlock()
	go m.sched.run(ctx)
	return nil
}

// baseContext returns the context background runs derive from.
func (m *Module) baseContext() context.Context {
	m.baseMu.RLock()
	defer m.baseMu.RUnlock()
	return m.base
}

// loadSchedule lists the enabled integrations whose type syncs. It also
// prunes the rate trackers of deleted Proxmox integrations.
func (m *Module) loadSchedule(ctx context.Context) ([]schedItem, error) {
	rows, err := m.repo.listEnabled(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]schedItem, 0, len(rows))
	for _, r := range rows {
		e, ok := m.reg.get(r.Type)
		if !ok || !e.def.SupportsSync {
			continue
		}
		out = append(out, schedItem{ID: r.ID, Interval: time.Duration(r.Interval) * time.Second, Version: r.Version})
	}
	if ids, err := m.repo.listIDsOfType(ctx, proxmoxTypeName); err == nil {
		m.pve.rates.retain(ids)
	}
	return out, nil
}
