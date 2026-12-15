package app

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/middleware"
	"github.com/infradash/infradash/internal/server/realtime"
)

// apiPrefix is the base path of the REST API.
const apiPrefix = "/api/v1"

// authMiddlewares is the part of *auth.Service used by the router.
type authMiddlewares interface {
	Authenticate(next http.Handler) http.Handler
	Enforce2FASetup(next http.Handler) http.Handler
	CSRF(next http.Handler) http.Handler
}

// newRouter builds the HTTP handler:
//
//	/                RequestID → RealIP → Recoverer → Logger → SecurityHeaders
//	├─ root routes   core.RootRoutes (health, agent API, webhooks, install.sh)
//	├─ /api/v1       [DevCORS] → OriginCheck → APITimeout → Authenticate (soft) → CSRF
//	│  ├─ public     core.PublicAPIRoutes (login, setup, version, WebSocket)
//	│  └─ private    RequireAuth → Enforce2FASetup → core.Module routes
//	└─ otherwise     SPA for GET/HEAD, JSON 404 for the rest
//
// CSRF runs for the whole API group, public routes included: a request that
// carries a valid session cookie is cookie-authenticated wherever it goes, so
// e.g. POST /auth/login from a signed-in browser must present the session's
// token too (otherwise a forged request could swap the victim's session).
// Anonymous, bearer and MFA-pending requests pass through unchanged.
func newRouter(cfg *config.Config, log *slog.Logger, authSvc authMiddlewares, mods []core.Module, spa http.Handler) http.Handler {
	httpLog := log.With("component", "http")

	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		middleware.RealIP(cfg.TrustedProxies),
		middleware.Recoverer(httpLog),
		middleware.Logger(httpLog),
		middleware.SecurityHeaders(cfg),
	)

	for _, m := range mods {
		if rr, ok := m.(core.RootRoutes); ok {
			rr.RegisterRootRoutes(r)
		}
	}

	r.Route(apiPrefix, func(api chi.Router) {
		if cfg.Dev {
			api.Use(middleware.DevCORS(middleware.DevOrigins))
		}
		api.Use(
			middleware.OriginCheck(cfg),
			middleware.APITimeout(realtime.WSPath),
			authSvc.Authenticate,
			authSvc.CSRF,
		)
		// Unknown API routes must never fall through to the SPA.
		api.NotFound(apiNotFound)
		api.MethodNotAllowed(methodNotAllowed)

		api.Group(func(pub chi.Router) {
			for _, m := range mods {
				if p, ok := m.(core.PublicAPIRoutes); ok {
					p.RegisterPublicAPIRoutes(pub)
				}
			}
		})
		api.Group(func(priv chi.Router) {
			priv.Use(identity.RequireAuth, authSvc.Enforce2FASetup)
			for _, m := range mods {
				m.RegisterRoutes(priv)
			}
		})
	})

	r.NotFound(rootNotFound(spa))
	r.MethodNotAllowed(methodNotAllowed)
	return r
}
