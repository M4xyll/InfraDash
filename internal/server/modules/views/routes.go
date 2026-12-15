package views

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
//	GET    /topology/graph          topology:read
//	GET    /topology/layouts        topology:read
//	POST   /topology/layouts        topology:write
//	GET    /topology/layouts/{id}   topology:read
//	PUT    /topology/layouts/{id}   topology:write
//	DELETE /topology/layouts/{id}   topology:write
//	GET    /overview                overview:read
//	GET    /search                  authenticated (categories filtered by read permissions)
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermTopologyRead)
	write := identity.Require(identity.PermTopologyWrite)

	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.With(read).Get("/topology/graph", httpx.H(m.handleGraph))
		r.With(read).Get("/topology/layouts", httpx.H(m.handleListLayouts))
		r.With(write).Post("/topology/layouts", httpx.H(m.handleCreateLayout))
		r.With(read).Get("/topology/layouts/{id}", httpx.H(m.handleGetLayout))
		r.With(write).Put("/topology/layouts/{id}", httpx.H(m.handleReplaceLayout))
		r.With(write).Delete("/topology/layouts/{id}", httpx.H(m.handleDeleteLayout))

		r.With(identity.Require(identity.PermOverviewRead)).Get("/overview", httpx.H(m.handleOverview))

		// Each result category is filtered by its own read permission in the
		// service, so any authenticated caller may search.
		r.Get("/search", httpx.H(m.handleSearch))
	})
}
