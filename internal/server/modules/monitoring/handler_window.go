package monitoring

import (
	"net/http"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// handleWindowList serves GET /maintenance-windows?asset_id.
func (m *Module) handleWindowList(w http.ResponseWriter, r *http.Request) error {
	assetID, err := httpx.QueryUUID(r, "asset_id")
	if err != nil {
		return err
	}
	var asset *string
	if assetID != "" {
		asset = &assetID
	}
	items, err := listWindows(r.Context(), m.pool, asset)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleWindowCreate serves POST /maintenance-windows.
func (m *Module) handleWindowCreate(w http.ResponseWriter, r *http.Request) error {
	var in windowRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	w2, err := m.createWindow(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, w2)
	return nil
}

// handleWindowUpdate serves PATCH /maintenance-windows/{id}.
func (m *Module) handleWindowUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in windowRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	w2, err := m.updateWindow(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, w2)
	return nil
}

// handleWindowDelete serves DELETE /maintenance-windows/{id}.
func (m *Module) handleWindowDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteWindow(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
