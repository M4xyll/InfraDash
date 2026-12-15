// Package users implements user, role and API token administration
// (docs/api.md §2): users CRUD with last-administrator protection, roles as
// permission sets, the permission catalog, and API/kiosk tokens.
//
// Authorization rule applied everywhere on top of the route permissions: a
// caller can never grant, or act on an account holding, permissions they do
// not hold themselves (no privilege escalation through users:write).
package users

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/core"
)

// authService is the part of *auth.Service used by this module.
type authService interface {
	HashPassword(ctx context.Context, password string) (string, error)
	RevokeUserSessions(ctx context.Context, userID, exceptSessionID string) (int64, error)
}

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// Module is the users module.
type Module struct {
	pool  *pgxpool.Pool
	repo  *repository
	auth  authService
	audit auditLogger
	log   *slog.Logger
	now   func() time.Time
}

var _ core.Module = (*Module)(nil)

// New creates the users module. authSvc hashes passwords and revokes
// sessions when an account is deactivated or its password reset.
func New(d *core.Deps, authSvc *auth.Service) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || authSvc == nil {
		return nil, errors.New("users: missing dependencies (DB, Audit and the auth service are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Module{
		pool:  d.DB,
		repo:  &repository{db: d.DB},
		auth:  authSvc,
		audit: d.Audit,
		log:   log,
		now:   time.Now,
	}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "users" }
