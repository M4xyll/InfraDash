package energy

import (
	"github.com/go-chi/chi/v5"

	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// RegisterRoutes implements core.Module. Every route answers 404
// module_disabled while the energy module is switched off.
//
//	GET    /energy/summary                energy:read
//	GET    /energy/daily                  energy:read
//	GET    /energy/servers/{id}           energy:read
//	PUT    /energy/servers/{id}           energy:write
//	DELETE /energy/servers/{id}           energy:write
//	POST   /energy/servers/{id}/test      energy:write
//	GET    /energy/servers/{id}/history   energy:read
//	GET    /energy/pdus                   energy:read
//	POST   /energy/pdus                   energy:write
//	GET    /energy/pdus/{id}              energy:read
//	PATCH  /energy/pdus/{id}              energy:write
//	DELETE /energy/pdus/{id}              energy:write
//	POST   /energy/pdus/{id}/test         energy:write
//	GET    /energy/tariffs                energy:read
//	POST   /energy/tariffs                energy:write
//	PATCH  /energy/tariffs/{id}           energy:write
//	DELETE /energy/tariffs/{id}           energy:write
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermEnergyRead)
	write := identity.Require(identity.PermEnergyWrite)

	r.Group(func(r chi.Router) {
		r.Use(features.Gate(m.settings, features.Energy))

		r.With(read).Get("/energy/summary", httpx.H(m.handleSummary))
		r.With(read).Get("/energy/daily", httpx.H(m.handleDaily))

		r.With(read).Get("/energy/servers/{id}", httpx.H(m.handleGetSource))
		r.With(write).Put("/energy/servers/{id}", httpx.H(m.handlePutSource))
		r.With(write).Delete("/energy/servers/{id}", httpx.H(m.handleDeleteSource))
		r.With(write).Post("/energy/servers/{id}/test", httpx.H(m.handleTestSource))
		r.With(read).Get("/energy/servers/{id}/history", httpx.H(m.handleHistory))

		r.With(read).Get("/energy/pdus", httpx.H(m.handleListPDUs))
		r.With(write).Post("/energy/pdus", httpx.H(m.handleCreatePDU))
		r.With(read).Get("/energy/pdus/{id}", httpx.H(m.handleGetPDU))
		r.With(write).Patch("/energy/pdus/{id}", httpx.H(m.handleUpdatePDU))
		r.With(write).Delete("/energy/pdus/{id}", httpx.H(m.handleDeletePDU))
		r.With(write).Post("/energy/pdus/{id}/test", httpx.H(m.handleTestPDU))

		r.With(read).Get("/energy/tariffs", httpx.H(m.handleListTariffs))
		r.With(write).Post("/energy/tariffs", httpx.H(m.handleCreateTariff))
		r.With(write).Patch("/energy/tariffs/{id}", httpx.H(m.handleUpdateTariff))
		r.With(write).Delete("/energy/tariffs/{id}", httpx.H(m.handleDeleteTariff))
	})
}
