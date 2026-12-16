// Package system serves the operational endpoints: liveness (/healthz),
// readiness (/readyz, database ping) and the server version (/api/v1/version).
package system

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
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

	// In-app update sidecar (empty URL = disabled).
	updaterURL   string
	updaterToken string
	updateImage  string
	updaterHTTP  *http.Client
	audit        *audit.Logger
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
	return &Module{
		db:           d.DB,
		q:            d.DB,
		version:      d.Config.Version,
		updaterURL:   d.Config.UpdaterURL,
		updaterToken: d.Config.UpdaterToken,
		updateImage:  d.Config.UpdateImage,
		updaterHTTP:  &http.Client{Timeout: sidecarTimeout},
		audit:        d.Audit,
	}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "system" }

// RegisterRoutes implements core.Module.
//
//	GET   /updates/status    settings:write
//	POST  /updates/apply     settings:write
//	GET   /updates/jobs/{id} settings:write
//	GET   /metrics           metrics:read
func (m *Module) RegisterRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.With(identity.Require(identity.PermSettingsWrite)).Get("/updates/status", httpx.H(m.handleUpdateStatus))
		r.With(identity.Require(identity.PermSettingsWrite)).Post("/updates/apply", httpx.H(m.handleUpdateApply))
		r.With(identity.Require(identity.PermSettingsWrite)).Get("/updates/jobs/{id}", httpx.H(m.handleUpdateJob))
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
