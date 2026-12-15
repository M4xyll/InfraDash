// Package monitoring implements active monitoring and the asset status
// model (docs/api.md §7, architecture.md §5): ICMP/TCP/HTTP monitors with
// their checkers and scheduler, check results and uptime, the status engine
// deriving every asset's status from its signals, status history and the
// status summary. Notification channels live in their own module and react
// to the events published here (asset.status_changed, monitor.status_changed).
package monitoring

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/livecache"
	"github.com/infradash/infradash/internal/server/ratelimit"
)

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// settingsReader is the subset of *settings.Store used by this module.
type settingsReader interface {
	Int(key string) int64
}

// publisher is the subset of *events.Bus used by this module.
type publisher interface {
	Publish(eventType string, data any)
}

const (
	// manualCheckEvery is the minimum spacing of POST /monitors/{id}/check per monitor.
	manualCheckEvery = 5 * time.Second
	// scheduleLoadTimeout bounds the scheduler's (re)load query so a stuck
	// database cannot freeze the scheduling loop.
	scheduleLoadTimeout = 30 * time.Second
)

// Module is the monitoring module.
type Module struct {
	pool     *pgxpool.Pool
	audit    auditLogger
	settings settingsReader
	bus      publisher
	live     *livecache.Cache
	log      *slog.Logger

	checkers  checkerSet
	sched     *scheduler
	checkRate *ratelimit.Limiter

	// startedAt is when this process started; see assetSignals.AgentPending.
	startedAt  time.Time
	engineKick chan struct{}
	engineMu   sync.Mutex
	now        func() time.Time
}

var (
	_ core.Module  = (*Module)(nil)
	_ core.Starter = (*Module)(nil)
)

// New creates the monitoring module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Settings == nil || d.Bus == nil {
		return nil, errors.New("monitoring: missing dependencies (DB, Audit, Settings and Bus are required)")
	}
	var bus publisher = d.Bus
	return newModule(d.DB, d.Audit, d.Settings, bus, d.Live, d.Log), nil
}

func newModule(pool *pgxpool.Pool, a auditLogger, s settingsReader, bus publisher, live *livecache.Cache, log *slog.Logger) *Module {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if live == nil {
		live = livecache.New()
	}
	m := &Module{
		pool: pool, audit: a, settings: s, bus: bus, live: live, log: log,
		checkers:   defaultCheckers(),
		checkRate:  ratelimit.New(rate.Every(manualCheckEvery), 1),
		startedAt:  time.Now(),
		engineKick: make(chan struct{}, 1),
		now:        time.Now,
	}
	m.sched = newScheduler(log, func(ctx context.Context) ([]schedItem, error) {
		ctx, cancel := context.WithTimeout(ctx, scheduleLoadTimeout)
		defer cancel()
		return listEnabledSchedule(ctx, m.pool)
	}, m.scheduledCheck)
	return m
}

// Name implements core.Module.
func (m *Module) Name() string { return "monitoring" }

// Start implements core.Starter: the check scheduler, the status engine
// (every 5 s), the hourly results retention and the rate limiter cleanup.
// Every loop stops with ctx and is restarted after a panic.
func (m *Module) Start(ctx context.Context) error {
	m.startedAt = time.Now()
	go m.supervise(ctx, "scheduler", m.sched.run)
	go m.supervise(ctx, "status engine", m.runEngine)
	go m.supervise(ctx, "retention", m.runRetention)
	go m.supervise(ctx, "rate limiter", func(ctx context.Context) { m.checkRate.Run(ctx, time.Minute) })
	return nil
}

// supervise runs loop until ctx is done, restarting it (after a pause) if it
// panics or returns early.
func (m *Module) supervise(ctx context.Context, name string, loop func(context.Context)) {
	for ctx.Err() == nil {
		m.safely(name, func() { loop(ctx) })
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
			m.log.Warn("monitoring: restarting background loop", "loop", name)
		}
	}
}

// safely runs fn, logging instead of propagating a panic.
func (m *Module) safely(name string, fn func()) {
	defer func() {
		if p := recover(); p != nil {
			m.log.Error("monitoring: background task panicked", "task", name, "panic", p)
		}
	}()
	fn()
}

// monitorStatusChanged publishes a monitor transition and requests an early asset
// status evaluation.
func (m *Module) monitorStatusChanged(mon *Monitor, from, to, errMsg string) {
	var assetID *string
	if mon.Asset != nil {
		id := mon.Asset.ID
		assetID = &id
	}
	m.bus.Publish(events.MonitorStatusChanged, events.MonitorStatusChangedData{
		MonitorID: mon.ID, AssetID: assetID, Name: mon.Name, From: from, To: to, Error: errMsg,
	})
	if assetID != nil {
		m.kickEngine()
	}
}
