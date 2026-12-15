package authtest

import (
	"net/http"
	"net/netip"

	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// ClientIPHeader lets tests choose the client IP seen by the server.
const ClientIPHeader = "X-Test-Client-IP"

// DefaultClientIP is used when ClientIPHeader is absent.
const DefaultClientIP = "192.0.2.10"

// ProbePath is an authenticated route outside the mandatory-2FA allow-list
// (answers 204), used to test Enforce2FASetup end to end.
const ProbePath = "/api/v1/test/probe"

// NewRouter wires svc and modules the way the application does: client IP,
// soft authentication, CSRF; public routes; then authenticated routes behind
// RequireAuth and Enforce2FASetup.
func NewRouter(svc *auth.Service, modules ...core.Module) http.Handler {
	r := chi.NewRouter()
	r.Use(testClientIP)
	r.Use(svc.Authenticate)
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(svc.CSRF)
		authMod := svc.Module()
		all := append([]core.Module{authMod}, modules...)
		r.Group(func(r chi.Router) {
			for _, m := range all {
				if p, ok := m.(core.PublicAPIRoutes); ok {
					p.RegisterPublicAPIRoutes(r)
				}
			}
		})
		r.Group(func(r chi.Router) {
			r.Use(identity.RequireAuth, svc.Enforce2FASetup)
			for _, m := range all {
				m.RegisterRoutes(r)
			}
			r.Get("/test/probe", func(w http.ResponseWriter, _ *http.Request) { httpx.NoContent(w) })
		})
	})
	return r
}

func testClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get(ClientIPHeader)
		if raw == "" {
			raw = DefaultClientIP
		}
		if ip, err := netip.ParseAddr(raw); err == nil {
			r = r.WithContext(httpx.WithClientIP(r.Context(), ip))
		}
		next.ServeHTTP(w, r)
	})
}
