package integrations

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
//	GET    /integrations/types       integrations:read
//	GET    /integrations             integrations:read
//	POST   /integrations             integrations:write
//	GET    /integrations/{id}        integrations:read
//	PATCH  /integrations/{id}        integrations:write
//	DELETE /integrations/{id}        integrations:write
//	POST   /integrations/{id}/test   integrations:write
//	POST   /integrations/{id}/sync   integrations:write
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermIntegrationsRead)
	write := identity.Require(identity.PermIntegrationsWrite)

	r.With(read).Get("/integrations/types", httpx.H(m.handleListTypes))
	r.With(read).Get("/integrations", httpx.H(m.handleList))
	r.With(write).Post("/integrations", httpx.H(m.handleCreate))
	r.With(read).Get("/integrations/{id}", httpx.H(m.handleGet))
	r.With(write).Patch("/integrations/{id}", httpx.H(m.handleUpdate))
	r.With(write).Delete("/integrations/{id}", httpx.H(m.handleDelete))
	r.With(write).Post("/integrations/{id}/test", httpx.H(m.handleTest))
	r.With(write).Post("/integrations/{id}/sync", httpx.H(m.handleSync))
}
