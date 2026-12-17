// Package views serves the read-mostly composite views of the dashboard
// (docs/api.md §9): the topology graph and its saved layouts, the overview
// polled by the dashboard and TV screens, and the global search.
//
// The views read every inventory table (architecture.md §2 allows modules to
// read anything) and write only topology_layouts. They are built from a few
// set-based queries plus the in-memory live cache, never per-row lookups, so
// they stay fast on large inventories.
package views

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/events"
)

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// settingsReader is the subset of *settings.Store used by this module.
type settingsReader interface {
	String(key string) string
	Int(key string) int64
	Bool(key string) bool
}

// liveReader is the subset of *livecache.Cache used by this module.
type liveReader interface {
	Get(assetID string) (events.LiveMetrics, bool)
	All() []events.LiveMetrics
}

// Module is the views module.
type Module struct {
	pool     *pgxpool.Pool
	settings settingsReader
	live     liveReader
	audit    auditLogger
	now      func() time.Time
}

var _ core.Module = (*Module)(nil)

// New creates the views module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Settings == nil || d.Live == nil {
		return nil, errors.New("views: missing dependencies (DB, Audit, Settings and Live are required)")
	}
	return &Module{
		pool:     d.DB,
		settings: d.Settings,
		live:     d.Live,
		audit:    d.Audit,
		now:      time.Now,
	}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "views" }
