package inventory

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleListAssets serves GET /assets.
func (m *Module) handleListAssets(w http.ResponseWriter, r *http.Request) error {
	f, err := parseAssetFilter(r)
	if err != nil {
		return err
	}
	items, total, err := m.listAssets(r.Context(), f)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, f.Page))
	return nil
}

// handleCreateAsset serves POST /assets.
func (m *Module) handleCreateAsset(w http.ResponseWriter, r *http.Request) error {
	var in createAssetRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	a, err := m.createAsset(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, a)
	return nil
}

// handleGetAsset serves GET /assets/{id}.
func (m *Module) handleGetAsset(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	a, err := m.assetDetail(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, a)
	return nil
}

// handleUpdateAsset serves PATCH /assets/{id}.
func (m *Module) handleUpdateAsset(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateAssetRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	a, err := m.updateAsset(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, a)
	return nil
}

// handleDeleteAsset serves DELETE /assets/{id}.
func (m *Module) handleDeleteAsset(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteAsset(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleTree serves GET /assets/tree?location_id (a UUID or "none").
func (m *Module) handleTree(w http.ResponseWriter, r *http.Request) error {
	v := httpx.NewValidator()
	loc := parseRefFilter(v, "location_id", r.URL.Query().Get("location_id"))
	if err := v.Err(); err != nil {
		return err
	}
	tree, err := m.assetTree(r.Context(), loc)
	if err != nil {
		return err
	}
	httpx.OK(w, tree)
	return nil
}

// handleTags serves GET /assets/tags.
func (m *Module) handleTags(w http.ResponseWriter, r *http.Request) error {
	items, err := tagCounts(r.Context(), m.pool)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}
