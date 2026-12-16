package ipam

import (
	"github.com/go-chi/chi/v5"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
// GET    /ipam/summary                  ipam:read
// GET    /ipam/subnets                  ipam:read
// POST   /ipam/subnets                  ipam:write
// GET    /ipam/subnets/{id}             ipam:read
// PATCH  /ipam/subnets/{id}             ipam:write
// DELETE /ipam/subnets/{id}             ipam:write
// GET    /ipam/subnets/{id}/slots       ipam:read
// GET    /ipam/subnets/{id}/free        ipam:read
// POST   /ipam/subnets/{id}/allocate    ipam:write
// GET    /ipam/subnets/{id}/ranges      ipam:read
// POST   /ipam/subnets/{id}/ranges      ipam:write
// DELETE /ipam/subnets/{id}/ranges/{rid} ipam:write
// GET    /ipam/addresses                ipam:read
// POST   /ipam/addresses                ipam:write
// GET    /ipam/addresses/{id}           ipam:read
// PATCH  /ipam/addresses/{id}           ipam:write
// DELETE /ipam/addresses/{id}           ipam:write
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermIPAMRead)
	write := identity.Require(identity.PermIPAMWrite)

	r.Route("/ipam", func(r chi.Router) {
		r.With(read).Get("/summary", httpx.H(m.handleSummary))

		r.With(read).Get("/subnets", httpx.H(m.handleListSubnets))
		r.With(write).Post("/subnets", httpx.H(m.handleCreateSubnet))
		r.With(read).Get("/subnets/{id}", httpx.H(m.handleGetSubnet))
		r.With(write).Patch("/subnets/{id}", httpx.H(m.handleUpdateSubnet))
		r.With(write).Delete("/subnets/{id}", httpx.H(m.handleDeleteSubnet))
		r.With(read).Get("/subnets/{id}/slots", httpx.H(m.handleSlots))
		r.With(read).Get("/subnets/{id}/free", httpx.H(m.handleFree))
		r.With(write).Post("/subnets/{id}/allocate", httpx.H(m.handleAllocate))
		r.With(read).Get("/subnets/{id}/ranges", httpx.H(m.handleListRanges))
		r.With(write).Post("/subnets/{id}/ranges", httpx.H(m.handleCreateRange))
		r.With(write).Delete("/subnets/{id}/ranges/{rid}", httpx.H(m.handleDeleteRange))

		r.With(read).Get("/addresses", httpx.H(m.handleListAddresses))
		r.With(write).Post("/addresses", httpx.H(m.handleCreateAddress))
		r.With(read).Get("/addresses/{id}", httpx.H(m.handleGetAddress))
		r.With(write).Patch("/addresses/{id}", httpx.H(m.handleUpdateAddress))
		r.With(write).Delete("/addresses/{id}", httpx.H(m.handleDeleteAddress))
	})
}
