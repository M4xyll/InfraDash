package users

import (
	"net/http"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// handleListUsers serves GET /users.
func (m *Module) handleListUsers(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	roleID, err := httpx.QueryUUID(r, "role_id")
	if err != nil {
		return err
	}
	active, err := httpx.QueryBool(r, "is_active")
	if err != nil {
		return err
	}
	sort := strings.TrimSpace(r.URL.Query().Get("sort"))
	if _, ok := userSorts[sort]; !ok {
		return httpx.FieldError("sort", "is not a supported sort order")
	}
	items, total, err := m.repo.listUsers(r.Context(), userFilter{
		Q: httpx.QuerySearch(r), RoleID: roleID, IsActive: active, Sort: sort, Page: page,
	})
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreateUser serves POST /users.
func (m *Module) handleCreateUser(w http.ResponseWriter, r *http.Request) error {
	var in createUserRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	u, err := m.createUser(r.Context(), identity.FromContext(r.Context()), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, u)
	return nil
}

// handleGetUser serves GET /users/{id}.
func (m *Module) handleGetUser(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	u, err := getUser(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, u)
	return nil
}

// handleUpdateUser serves PATCH /users/{id}.
func (m *Module) handleUpdateUser(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateUserRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	u, err := m.updateUser(r.Context(), identity.FromContext(r.Context()), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, u)
	return nil
}

// handleResetPassword serves POST /users/{id}/reset-password.
func (m *Module) handleResetPassword(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in resetPasswordRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := m.resetPassword(r.Context(), identity.FromContext(r.Context()), id, &in); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleReset2FA serves POST /users/{id}/reset-2fa.
func (m *Module) handleReset2FA(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.reset2FA(r.Context(), identity.FromContext(r.Context()), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleDeleteUser serves DELETE /users/{id}.
func (m *Module) handleDeleteUser(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteUser(r.Context(), identity.FromContext(r.Context()), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
