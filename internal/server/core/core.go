// Package core defines the contract between the application wiring (package
// app) and feature modules (internal/server/modules/*).
//
// Each module package exports:
//
//	func New(d *core.Deps) (*Module, error)
//
// and *Module implements core.Module plus any of the optional interfaces below.
package core

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/livecache"
	"github.com/infradash/infradash/internal/server/secrets"
	"github.com/infradash/infradash/internal/server/settings"
)

// Deps are the shared services handed to every module.
type Deps struct {
	Config   *config.Config
	DB       *pgxpool.Pool
	Log      *slog.Logger // already tagged with the module name by app
	Bus      *events.Bus
	Audit    *audit.Logger
	Secrets  *secrets.Box
	Settings *settings.Store
	Live     *livecache.Cache
}

// Module is a feature module.
type Module interface {
	// Name is a short stable identifier ("inventory", "ipam"...).
	Name() string
	// RegisterRoutes mounts authenticated routes. r is rooted at /api/v1 and
	// already enforces: authentication (session or bearer), MFA completion,
	// CSRF for cookie sessions, mandatory-2FA gating. Each route must still
	// declare its permission with identity.Require / RequireAny.
	RegisterRoutes(r chi.Router)
}

// PublicAPIRoutes is implemented by modules exposing unauthenticated routes
// under /api/v1 (login, setup...). The principal may still be present in the
// context when a valid session/token was sent. Modules must apply their own
// rate limits.
type PublicAPIRoutes interface {
	RegisterPublicAPIRoutes(r chi.Router)
}

// RootRoutes is implemented by modules exposing routes outside /api/v1
// (agent API, inbound webhooks, /install.sh). Paths are absolute. No auth
// middleware runs: the module authenticates requests itself.
type RootRoutes interface {
	RegisterRootRoutes(r chi.Router)
}

// Starter is implemented by modules with background work. Start must return
// quickly after launching goroutines; those goroutines must stop when ctx is
// cancelled.
type Starter interface {
	Start(ctx context.Context) error
}
