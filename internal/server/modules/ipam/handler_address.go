package ipam

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleListAddresses serves GET /ipam/addresses.
func (m *Module) handleListAddresses(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f := addressFilter{Q: httpx.QuerySearch(r)}
	if f.Status, err = httpx.QueryEnum(r, "status", ipStatuses...); err != nil {
		return err
	}
	if f.AssetID, err = httpx.QueryUUID(r, "asset_id"); err != nil {
		return err
	}
	if f.SubnetID, err = httpx.QueryUUID(r, "subnet_id"); err != nil {
		return err
	}
	if f.Version, err = queryVersion(r); err != nil {
		return err
	}
	if f.Source, err = httpx.QueryEnum(r, "source", sources...); err != nil {
		return err
	}
	items, total, err := listAddresses(r.Context(), m.pool, f, page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreateAddress serves POST /ipam/addresses.
func (m *Module) handleCreateAddress(w http.ResponseWriter, r *http.Request) error {
	var in addressCreateRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	ip, err := m.createAddress(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, ip)
	return nil
}

// handleGetAddress serves GET /ipam/addresses/{id}.
func (m *Module) handleGetAddress(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	ip, err := getAddress(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, ip)
	return nil
}

// handleUpdateAddress serves PATCH /ipam/addresses/{id}.
func (m *Module) handleUpdateAddress(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in addressPatchRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	ip, err := m.updateAddress(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, ip)
	return nil
}

// handleDeleteAddress serves DELETE /ipam/addresses/{id} (release).
func (m *Module) handleDeleteAddress(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteAddress(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleSummary serves GET /ipam/summary.
func (m *Module) handleSummary(w http.ResponseWriter, r *http.Request) error {
	s, err := m.summary(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}
