// Package auditlog exposes the audit log over HTTP (GET /api/v1/audit) and
// purges entries older than the audit.retention_days setting. Entries are
// written by audit.Logger from every module.
package auditlog

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// settingsReader is the subset of *settings.Store used by this module.
type settingsReader interface {
	Int(key string) int64
}

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// Module is the audit log module.
type Module struct {
	repo     *repository
	settings settingsReader
	audit    auditLogger
	log      *slog.Logger
	now      func() time.Time
}

var (
	_ core.Module  = (*Module)(nil)
	_ core.Starter = (*Module)(nil)
)

// New creates the audit log module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Settings == nil || d.Audit == nil {
		return nil, errors.New("auditlog: missing dependencies (DB, Settings and Audit are required)")
	}
	return newModule(d.DB, d.Settings, d.Audit, d.Log), nil
}

func newModule(pool *pgxpool.Pool, s settingsReader, a auditLogger, log *slog.Logger) *Module {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Module{repo: &repository{db: pool}, settings: s, audit: a, log: log, now: time.Now}
}

// Name implements core.Module.
func (m *Module) Name() string { return "auditlog" }

// RegisterRoutes implements core.Module.
//
//	GET /audit   audit:read
func (m *Module) RegisterRoutes(r chi.Router) {
	r.With(identity.RequireAuth, identity.Require(identity.PermAuditRead)).
		Get("/audit", httpx.H(m.handleList))
}

// Start implements core.Starter: launches the daily retention purge.
func (m *Module) Start(ctx context.Context) error {
	go m.runPurge(ctx)
	return nil
}
