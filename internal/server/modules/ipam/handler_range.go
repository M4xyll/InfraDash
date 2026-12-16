package ipam

import (
	"net/http"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// handleListRanges serves GET /ipam/subnets/{id}/ranges.
func (m *Module) handleListRanges(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if _, err := getSubnet(r.Context(), m.pool, id); err != nil {
		return err
	}
	ranges, err := listRanges(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(ranges))
	return nil
}

// handleCreateRange serves POST /ipam/subnets/{id}/ranges.
func (m *Module) handleCreateRange(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in rangeCreateRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	ranges, err := m.createRange(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.Created(w, httpx.NewItems(ranges))
	return nil
}

// handleDeleteRange serves DELETE /ipam/subnets/{id}/ranges/{rid}.
func (m *Module) handleDeleteRange(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	rid, err := httpx.PathUUID(r, "rid")
	if err != nil {
		return err
	}
	if err := m.deleteRange(r.Context(), id, rid); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
