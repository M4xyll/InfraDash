package ipam

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleListSubnets serves GET /ipam/subnets.
func (m *Module) handleListSubnets(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f := subnetFilter{Q: httpx.QuerySearch(r)}
	if f.LocationID, err = httpx.QueryUUID(r, "location_id"); err != nil {
		return err
	}
	if f.Version, err = queryVersion(r); err != nil {
		return err
	}
	if f.IsPublic, err = httpx.QueryBool(r, "is_public"); err != nil {
		return err
	}
	items, total, err := listSubnets(r.Context(), m.pool, f, page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreateSubnet serves POST /ipam/subnets.
func (m *Module) handleCreateSubnet(w http.ResponseWriter, r *http.Request) error {
	var in subnetCreateRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	s, err := m.createSubnet(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, s)
	return nil
}

// handleGetSubnet serves GET /ipam/subnets/{id}.
func (m *Module) handleGetSubnet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	s, err := getSubnet(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}

// handleUpdateSubnet serves PATCH /ipam/subnets/{id}.
func (m *Module) handleUpdateSubnet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in subnetPatchRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	s, err := m.updateSubnet(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}

// handleDeleteSubnet serves DELETE /ipam/subnets/{id}.
func (m *Module) handleDeleteSubnet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteSubnet(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
