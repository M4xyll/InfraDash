package auth

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/ratelimit"
)

// RegisterPublicAPIRoutes implements core.PublicAPIRoutes. These routes work
// without a fully authenticated principal and apply their own rate limits.
//
//	GET  /setup/status      public
//	POST /setup             public, 5/min/IP, one-time setup token
//	POST /auth/login        public, 10/min/IP
//	POST /auth/2fa/verify   MFA-pending session, 5/min/IP
//	POST /auth/logout       any (no-op without a session)
func (m *module) RegisterPublicAPIRoutes(r chi.Router) {
	s := m.svc
	byIP := ratelimit.ByClientIP
	r.Get("/setup/status", httpx.H(s.handleSetupStatus))
	r.With(s.limits.setup.Middleware(byIP)).Post("/setup", httpx.H(s.handleSetup))
	r.With(s.limits.login.Middleware(byIP)).Post("/auth/login", httpx.H(s.handleLogin))
	r.With(s.limits.verify.Middleware(byIP)).Post("/auth/2fa/verify", httpx.H(s.handleVerify2FA))
	// CSRF is applied here too so forced logout is impossible however the
	// public group is wired (the check is idempotent).
	r.With(s.CSRF).Post("/auth/logout", httpx.H(s.handleLogout))
}

// RegisterRoutes implements core.Module. All routes are [authenticated] in
// docs/api.md; account-management routes additionally require an interactive
// session (API tokens may read /auth/me but never change credentials).
func (m *module) RegisterRoutes(r chi.Router) {
	s := m.svc
	sensitive := s.limits.sensitive.Middleware(byUser)
	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)
		r.Get("/auth/me", httpx.H(s.handleGetMe))

		r.Group(func(r chi.Router) {
			r.Use(identity.RequireSession)
			r.Patch("/auth/me", httpx.H(s.handlePatchMe))
			r.With(sensitive).Post("/auth/password", httpx.H(s.handleChangePassword))
			r.Post("/auth/2fa/setup", httpx.H(s.handleTOTPSetup))
			r.With(sensitive).Post("/auth/2fa/enable", httpx.H(s.handleTOTPEnable))
			r.With(sensitive).Post("/auth/2fa/disable", httpx.H(s.handleTOTPDisable))
			r.Get("/auth/sessions", httpx.H(s.handleListSessions))
			r.Delete("/auth/sessions/{id}", httpx.H(s.handleRevokeSession))
		})
	})
}

// byUser keys rate limits by authenticated user (falls back to client IP).
func byUser(r *http.Request) string {
	if p := identity.FromContext(r.Context()); p != nil {
		return "user:" + p.UserID
	}
	return ratelimit.ByClientIP(r)
}
