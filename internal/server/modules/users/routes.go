package users

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
//	GET    /permissions                    authenticated
//	GET    /users                          users:read
//	POST   /users                          users:write
//	GET    /users/{id}                     users:read
//	PATCH  /users/{id}                     users:write
//	POST   /users/{id}/reset-password      users:write
//	POST   /users/{id}/reset-2fa           users:write
//	DELETE /users/{id}                     users:write
//	GET    /roles                          users:read
//	POST   /roles                          users:write
//	PATCH  /roles/{id}                     users:write
//	DELETE /roles/{id}                     users:write
//	GET    /tokens                         authenticated (others' tokens: users:read)
//	POST   /tokens                         authenticated, interactive session only
//	DELETE /tokens/{id}                    owner, or users:write
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermUsersRead)
	write := identity.Require(identity.PermUsersWrite)

	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.Get("/permissions", httpx.H(m.handleListPermissions))

		r.With(read).Get("/users", httpx.H(m.handleListUsers))
		r.With(write).Post("/users", httpx.H(m.handleCreateUser))
		r.With(read).Get("/users/{id}", httpx.H(m.handleGetUser))
		r.With(write).Patch("/users/{id}", httpx.H(m.handleUpdateUser))
		r.With(write).Post("/users/{id}/reset-password", httpx.H(m.handleResetPassword))
		r.With(write).Post("/users/{id}/reset-2fa", httpx.H(m.handleReset2FA))
		r.With(write).Delete("/users/{id}", httpx.H(m.handleDeleteUser))

		r.With(read).Get("/roles", httpx.H(m.handleListRoles))
		r.With(write).Post("/roles", httpx.H(m.handleCreateRole))
		r.With(write).Patch("/roles/{id}", httpx.H(m.handleUpdateRole))
		r.With(write).Delete("/roles/{id}", httpx.H(m.handleDeleteRole))

		// Ownership-based authorization is enforced in the service.
		r.Get("/tokens", httpx.H(m.handleListTokens))
		r.With(identity.RequireSession).Post("/tokens", httpx.H(m.handleCreateToken))
		r.Delete("/tokens/{id}", httpx.H(m.handleRevokeToken))
	})
}
