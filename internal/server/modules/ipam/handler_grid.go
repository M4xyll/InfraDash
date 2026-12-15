package ipam

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// maxSlotOffset is the size of the largest accepted IPv4 subnet (/8).
const maxSlotOffset = 1 << (32 - minBitsV4)

// handleSlots serves GET /ipam/subnets/{id}/slots?offset&limit. The offset
// spans the whole subnet (up to 2^24 for an IPv4 /8), beyond the generic
// pagination bound.
func (m *Module) handleSlots(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var page httpx.Page
	if page.Limit, err = queryInt(r, "limit", defaultSlotLimit, 1, maxSlotLimit); err != nil {
		return err
	}
	if page.Offset, err = queryInt(r, "offset", 0, 0, maxSlotOffset); err != nil {
		return err
	}
	list, err := m.slots(r.Context(), id, page)
	if err != nil {
		return err
	}
	httpx.OK(w, list)
	return nil
}

// handleFree serves GET /ipam/subnets/{id}/free?limit.
func (m *Module) handleFree(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	limit, err := queryInt(r, "limit", defaultFreeLimit, 1, maxFreeLimit)
	if err != nil {
		return err
	}
	items, err := m.freeAddresses(r.Context(), id, limit)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleAllocate serves POST /ipam/subnets/{id}/allocate.
func (m *Module) handleAllocate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in allocateRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	ip, err := m.allocate(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.Created(w, ip)
	return nil
}
