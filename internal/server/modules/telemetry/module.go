// Package telemetry implements the agent side of InfraDash (docs/api.md §6,
// docs/agent-protocol.md §1-4): enrollment tokens and enrollment, the agent
// report ingestion API, agent administration, binary and install script
// distribution, metric series, bandwidth summaries and the background jobs
// that keep them fresh (rollups, retention, live publishers, connection
// watcher).
//
// Inventory reconciliation and guest live metrics are delegated to the
// shared discovery package; this module never reimplements them.
package telemetry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/deploy"
	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/livecache"
	"github.com/infradash/infradash/internal/server/ratelimit"
	"github.com/infradash/infradash/internal/server/settings"
	"github.com/infradash/infradash/pkg/protocol"
)

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// reconciler is the subset of *discovery.Reconciler used by report ingestion
// (an interface so tests can observe the calls).
type reconciler interface {
	ApplyInventory(ctx context.Context, assetID string, inv *protocol.Inventory, opts discovery.ApplyOptions) (*discovery.Result, error)
	ApplyGuestReports(ctx context.Context, reportingAssetID string, reports []protocol.GuestReport, at time.Time) error
}

// Module is the telemetry module.
type Module struct {
	cfg      *config.Config
	pool     *pgxpool.Pool
	repo     *repository
	bus      *events.Bus
	audit    auditLogger
	settings *settings.Store
	live     *livecache.Cache
	disc     reconciler
	log      *slog.Logger
	now      func() time.Time

	installScript []byte
	enrollLimiter *ratelimit.Limiter
	reportLimiter *agentLimiter
	conns         *connTracker
	warnings      *logThrottle
}

var (
	_ core.Module     = (*Module)(nil)
	_ core.RootRoutes = (*Module)(nil)
	_ core.Starter    = (*Module)(nil)
)

// enrollPerMinute is the per-IP enrollment rate limit (agent-protocol.md §1).
const enrollPerMinute = 10

// New creates the telemetry module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Config == nil || d.Bus == nil || d.Audit == nil || d.Settings == nil || d.Live == nil {
		return nil, errors.New("telemetry: missing dependencies (Config, DB, Bus, Audit, Settings and Live are required)")
	}
	return newModule(d, discovery.New(d)), nil
}

// newModule builds the module without validating d (unit tests pass partial
// dependencies for handlers that never touch them).
func newModule(d *core.Deps, disc reconciler) *Module {
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Module{
		cfg:           d.Config,
		pool:          d.DB,
		repo:          &repository{db: d.DB},
		bus:           d.Bus,
		audit:         d.Audit,
		settings:      d.Settings,
		live:          d.Live,
		disc:          disc,
		log:           log,
		now:           time.Now,
		installScript: deploy.InstallScript,
		enrollLimiter: ratelimit.PerMinute(enrollPerMinute),
		reportLimiter: newAgentLimiter(),
		conns:         newConnTracker(),
		warnings:      newLogThrottle(time.Minute),
	}
}

// Name implements core.Module.
func (m *Module) Name() string { return "telemetry" }

// Start implements core.Starter: launches the background jobs (jobs.go).
func (m *Module) Start(ctx context.Context) error {
	m.startJobs(ctx)
	return nil
}
