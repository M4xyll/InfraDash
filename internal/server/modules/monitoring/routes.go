package monitoring

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
//	GET    /monitors                 monitoring:read
//	POST   /monitors                 monitoring:write
//	GET    /monitors/{id}            monitoring:read
//	PATCH  /monitors/{id}            monitoring:write
//	DELETE /monitors/{id}            monitoring:write
//	GET    /monitors/{id}/results    monitoring:read
//	POST   /monitors/{id}/check      monitoring:write
//	GET    /status/summary           monitoring:read
//	GET    /status/events            monitoring:read
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermMonitoringRead)
	write := identity.Require(identity.PermMonitoringWrite)

	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.With(read).Get("/monitors", httpx.H(m.handleList))
		r.With(write).Post("/monitors", httpx.H(m.handleCreate))
		r.With(read).Get("/monitors/{id}", httpx.H(m.handleGet))
		r.With(write).Patch("/monitors/{id}", httpx.H(m.handleUpdate))
		r.With(write).Delete("/monitors/{id}", httpx.H(m.handleDelete))
		r.With(read).Get("/monitors/{id}/results", httpx.H(m.handleResults))
		r.With(write).Post("/monitors/{id}/check", httpx.H(m.handleCheck))

		r.With(read).Get("/status/summary", httpx.H(m.handleSummary))
		r.With(read).Get("/status/events", httpx.H(m.handleEvents))
	})
}
