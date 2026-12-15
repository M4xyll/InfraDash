package users

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// handleListRoles serves GET /roles.
func (m *Module) handleListRoles(w http.ResponseWriter, r *http.Request) error {
	items, err := m.repo.listRoles(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleCreateRole serves POST /roles.
func (m *Module) handleCreateRole(w http.ResponseWriter, r *http.Request) error {
	var in roleRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	role, err := m.createRole(r.Context(), identity.FromContext(r.Context()), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, role)
	return nil
}

// handleUpdateRole serves PATCH /roles/{id}.
func (m *Module) handleUpdateRole(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in roleRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	role, err := m.updateRole(r.Context(), identity.FromContext(r.Context()), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, role)
	return nil
}

// handleDeleteRole serves DELETE /roles/{id}.
func (m *Module) handleDeleteRole(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteRole(r.Context(), identity.FromContext(r.Context()), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleListPermissions serves GET /permissions (the grantable catalog).
func (m *Module) handleListPermissions(w http.ResponseWriter, _ *http.Request) error {
	httpx.OK(w, httpx.NewItems(identity.Catalog))
	return nil
}
