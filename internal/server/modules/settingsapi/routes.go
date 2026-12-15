package settingsapi

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// RegisterRoutes implements core.Module (r is rooted at /api/v1, authenticated).
func (m *Module) RegisterRoutes(r chi.Router) {
	r.With(identity.Require(identity.PermSettingsRead)).Get("/settings", httpx.H(m.handleGet))
	// Any authenticated user: the public subset drives UI thresholds and the
	// instance name (also allowed while mandatory 2FA setup is pending).
	r.Get("/settings/public", httpx.H(m.handleGetPublic))
	r.With(identity.Require(identity.PermSettingsWrite)).Patch("/settings", httpx.H(m.handlePatch))
}
