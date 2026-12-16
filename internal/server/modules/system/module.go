// Package system serves the operational endpoints: liveness (/healthz),
// readiness (/readyz, database ping) and the server version (/api/v1/version).
package system

import (
	"context"
	"errors"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// readyTimeout bounds the readiness database ping.
const readyTimeout = 2 * time.Second

// metricsQueryTimeout bounds the database queries behind /metrics.
const metricsQueryTimeout = 5 * time.Second

// pinger is satisfied by *pgxpool.Pool.
type pinger interface {
	Ping(ctx context.Context) error
}

// Module is the system module.
type Module struct {
	db      pinger
	q       db.Querier
	version string
}

var (
	_ core.Module          = (*Module)(nil)
	_ core.RootRoutes      = (*Module)(nil)
	_ core.PublicAPIRoutes = (*Module)(nil)
)

// New creates the module.
func New(d *core.Deps) (*Module, error) {
	if d.DB == nil || d.Config == nil {
		return nil, errors.New("system: database pool and config are required")
	}
	return &Module{db: d.DB, q: d.DB, version: d.Config.Version}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "system" }

// RegisterRoutes implements core.Module.
//
//	GET /metrics    metrics:read
func (m *Module) RegisterRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.With(identity.Require(identity.PermMetricsRead)).Get("/metrics", httpx.H(m.handleMetrics))
	})
}

// RegisterRootRoutes implements core.RootRoutes. HEAD is accepted too: some
// load balancers probe with it.
func (m *Module) RegisterRootRoutes(r chi.Router) {
	r.Get("/healthz", m.handleHealth)
	r.Head("/healthz", m.handleHealth)
	r.Get("/readyz", m.handleReady)
	r.Head("/readyz", m.handleReady)
}

// RegisterPublicAPIRoutes implements core.PublicAPIRoutes.
func (m *Module) RegisterPublicAPIRoutes(r chi.Router) {
	r.Get("/version", m.handleVersion)
}
