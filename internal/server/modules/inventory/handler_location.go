package inventory

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleListLocations serves GET /locations.
func (m *Module) handleListLocations(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, total, err := listLocations(r.Context(), m.pool, httpx.QuerySearch(r), page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreateLocation serves POST /locations.
func (m *Module) handleCreateLocation(w http.ResponseWriter, r *http.Request) error {
	var in locationRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	loc, err := m.createLocation(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, loc)
	return nil
}

// handleGetLocation serves GET /locations/{id}.
func (m *Module) handleGetLocation(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	loc, err := getLocation(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, loc)
	return nil
}

// handleUpdateLocation serves PATCH /locations/{id}.
func (m *Module) handleUpdateLocation(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in locationRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	loc, err := m.updateLocation(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, loc)
	return nil
}

// handleDeleteLocation serves DELETE /locations/{id}.
func (m *Module) handleDeleteLocation(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteLocation(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
