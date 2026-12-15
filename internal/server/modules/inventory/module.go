// Package inventory implements locations and the unified asset tree
// (servers > VMs > containers) of docs/api.md §3: CRUD, the per-location
// tree, tag statistics and the asset detail view.
//
// Invariants maintained here (the schema cannot express them):
//   - kind/parent rules: a server has no parent, a VM's parent is a server,
//     a container's parent is a server or a VM; parents never form a cycle;
//   - location is denormalised: VMs and containers always carry the
//     location_id of their root server, so location filters and counts need no
//     recursive query;
//   - discovered assets (source <> 'manual') keep their runtime fields under
//     the control of discovery; only user fields are editable.
package inventory

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
)

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// publisher is the subset of *events.Bus used by this module.
type publisher interface {
	Publish(eventType string, data any)
}

// liveCache is the subset of *livecache.Cache used by this module.
type liveCache interface {
	Get(assetID string) (events.LiveMetrics, bool)
	Delete(assetID string)
}

// Module is the inventory module.
type Module struct {
	pool  *pgxpool.Pool
	audit auditLogger
	bus   publisher
	live  liveCache
	log   *slog.Logger
}

var _ core.Module = (*Module)(nil)

// New creates the inventory module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Bus == nil || d.Live == nil {
		return nil, errors.New("inventory: missing dependencies (DB, Audit, Bus and Live are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Module{pool: d.DB, audit: d.Audit, bus: d.Bus, live: d.Live, log: log}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "inventory" }
