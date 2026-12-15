package telemetry

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleListAgents serves GET /agents?status&online&q&limit&offset.
func (m *Module) handleListAgents(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	var f agentFilter
	if f.Status, err = httpx.QueryEnum(r, "status", agentActive, agentRevoked); err != nil {
		return err
	}
	if f.Online, err = httpx.QueryBool(r, "online"); err != nil {
		return err
	}
	f.Q = httpx.QuerySearch(r)
	items, total, err := m.repo.listAgents(r.Context(), f, page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleGetAgent serves GET /agents/{id}.
func (m *Module) handleGetAgent(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	ag, err := getAgent(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, ag)
	return nil
}

// handleUpdateAgent serves PATCH /agents/{id}.
func (m *Module) handleUpdateAgent(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateAgentRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	ag, err := m.updateAgent(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, ag)
	return nil
}

// handleRevokeAgent serves POST /agents/{id}/revoke.
func (m *Module) handleRevokeAgent(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	ag, err := m.revokeAgent(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, ag)
	return nil
}

// handleDeleteAgent serves DELETE /agents/{id}.
func (m *Module) handleDeleteAgent(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteAgent(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
