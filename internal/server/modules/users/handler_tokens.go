package users

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// handleListTokens serves GET /tokens?user_id.
func (m *Module) handleListTokens(w http.ResponseWriter, r *http.Request) error {
	userID, err := httpx.QueryUUID(r, "user_id")
	if err != nil {
		return err
	}
	items, err := m.listTokens(r.Context(), identity.FromContext(r.Context()), userID)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleCreateToken serves POST /tokens.
func (m *Module) handleCreateToken(w http.ResponseWriter, r *http.Request) error {
	var in createTokenRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := m.createToken(r.Context(), identity.FromContext(r.Context()), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, out)
	return nil
}

// handleRevokeToken serves DELETE /tokens/{id}.
func (m *Module) handleRevokeToken(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.revokeToken(r.Context(), identity.FromContext(r.Context()), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
