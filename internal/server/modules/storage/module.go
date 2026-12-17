// Package storage implements storage pools, allocations, backup targets and
// backup jobs (docs/api.md §5): CRUD, the capacity summary, the backup job
// report endpoint used by backup scripts, and a background watcher that
// publishes storage.threshold events when a pool or backup target fills up.
//
// Invariants maintained here (the schema cannot express them all):
//   - discovered pools and allocations (source <> 'manual') keep their runtime
//     fields under the control of discovery: only a pool's location_id and
//     notes are editable, discovered allocations are read-only;
//   - manual pools and manual backup targets never report used > total;
//   - backup targets measured by an agent (capacity_source = 'agent') get
//     their total/used from the agent only.
package storage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/core"
)

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// publisher is the subset of *events.Bus used by this module.
type publisher interface {
	Publish(eventType string, data any)
}

// settingsReader is the subset of *settings.Store used by this module.
type settingsReader interface {
	Int(key string) int64
	Bool(key string) bool
}

// Module is the storage module (core.Module, core.Starter).
type Module struct {
	pool     *pgxpool.Pool
	audit    auditLogger
	bus      publisher
	settings settingsReader
	log      *slog.Logger
	now      func() time.Time

	// watcher state (threshold edge detection), see watcher.go.
	watchInterval time.Duration
	thresholds    *thresholdTracker
}

var (
	_ core.Module  = (*Module)(nil)
	_ core.Starter = (*Module)(nil)
)

// New creates the storage module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Bus == nil || d.Settings == nil {
		return nil, errors.New("storage: missing dependencies (DB, Audit, Bus and Settings are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Module{
		pool:          d.DB,
		audit:         d.Audit,
		bus:           d.Bus,
		settings:      d.Settings,
		log:           log,
		now:           time.Now,
		watchInterval: defaultWatchInterval,
		thresholds:    newThresholdTracker(thresholdHysteresisPct),
	}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "storage" }

// Start implements core.Starter: launches the capacity threshold watcher.
func (m *Module) Start(ctx context.Context) error {
	go m.runWatcher(ctx)
	return nil
}
