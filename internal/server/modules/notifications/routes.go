package notifications

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
//	GET    /notifications/channels             monitoring:read
//	POST   /notifications/channels             monitoring:write
//	GET    /notifications/channels/{id}        monitoring:read
//	PATCH  /notifications/channels/{id}        monitoring:write
//	DELETE /notifications/channels/{id}        monitoring:write
//	POST   /notifications/channels/{id}/test   monitoring:write
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermMonitoringRead)
	write := identity.Require(identity.PermMonitoringWrite)

	const base = "/notifications/channels"
	r.With(read).Get(base, httpx.H(m.handleList))
	r.With(write).Post(base, httpx.H(m.handleCreate))
	r.With(read).Get(base+"/{id}", httpx.H(m.handleGet))
	r.With(write).Patch(base+"/{id}", httpx.H(m.handleUpdate))
	r.With(write).Delete(base+"/{id}", httpx.H(m.handleDelete))
	r.With(write).Post(base+"/{id}/test", httpx.H(m.handleTest))
}
