package auth

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// handleListSessions serves GET /auth/sessions (own live sessions).
func (s *Service) handleListSessions(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	items, err := s.repo.listUserSessions(ctx, p.UserID, s.idleTimeout())
	if err != nil {
		return err
	}
	for i := range items {
		items[i].Current = items[i].ID == p.SessionID
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleRevokeSession serves DELETE /auth/sessions/{id} (own sessions only;
// other users' sessions answer 404).
func (s *Service) handleRevokeSession(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	found, err := s.repo.deleteSessionByID(ctx, p.UserID, id)
	if err != nil {
		return err
	}
	if !found {
		return httpx.NotFound("Session")
	}
	if id == p.SessionID {
		s.clearSessionCookie(w)
	}
	s.audit.Log(ctx, audit.Entry{Action: actionSessionRevoke, TargetType: "session", TargetID: id,
		Metadata: map[string]any{"user_id": p.UserID, "current": id == p.SessionID}})
	httpx.NoContent(w)
	return nil
}
