package inventory

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
//	GET    /locations          assets:read
//	POST   /locations          assets:write
//	GET    /locations/{id}     assets:read
//	PATCH  /locations/{id}     assets:write
//	DELETE /locations/{id}     assets:write
//	GET    /assets             assets:read
//	POST   /assets             assets:write
//	GET    /assets/tree        assets:read
//	GET    /assets/tags        assets:read
//	GET    /assets/{id}        assets:read
//	PATCH  /assets/{id}        assets:write
//	DELETE /assets/{id}        assets:write
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermAssetsRead)
	write := identity.Require(identity.PermAssetsWrite)

	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.With(read).Get("/locations", httpx.H(m.handleListLocations))
		r.With(write).Post("/locations", httpx.H(m.handleCreateLocation))
		r.With(read).Get("/locations/{id}", httpx.H(m.handleGetLocation))
		r.With(write).Patch("/locations/{id}", httpx.H(m.handleUpdateLocation))
		r.With(write).Delete("/locations/{id}", httpx.H(m.handleDeleteLocation))

		r.With(read).Get("/assets", httpx.H(m.handleListAssets))
		r.With(write).Post("/assets", httpx.H(m.handleCreateAsset))
		// Static segments are registered before /assets/{id}; chi prefers
		// them anyway, this keeps the table readable.
		r.With(read).Get("/assets/tree", httpx.H(m.handleTree))
		r.With(read).Get("/assets/tags", httpx.H(m.handleTags))
		r.With(read).Get("/assets/{id}", httpx.H(m.handleGetAsset))
		r.With(write).Patch("/assets/{id}", httpx.H(m.handleUpdateAsset))
		r.With(write).Delete("/assets/{id}", httpx.H(m.handleDeleteAsset))
	})
}
