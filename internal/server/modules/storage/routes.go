package storage

import (
	"github.com/go-chi/chi/v5"

	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// RegisterRoutes implements core.Module.
//
//	GET    /storage/summary              storage:read
//	GET    /storage/pools                storage:read
//	POST   /storage/pools                storage:write
//	GET    /storage/pools/{id}           storage:read
//	PATCH  /storage/pools/{id}           storage:write
//	DELETE /storage/pools/{id}           storage:write
//	GET    /storage/allocations          storage:read
//	POST   /storage/allocations          storage:write
//	PATCH  /storage/allocations/{id}     storage:write (manual only)
//	DELETE /storage/allocations/{id}     storage:write (manual only)
//	GET    /backups/targets              storage:read
//	POST   /backups/targets              storage:write
//	GET    /backups/targets/{id}         storage:read
//	PATCH  /backups/targets/{id}         storage:write
//	DELETE /backups/targets/{id}         storage:write
//	GET    /backups/jobs                 storage:read
//	POST   /backups/jobs                 storage:write
//	GET    /backups/jobs/{id}            storage:read
//	PATCH  /backups/jobs/{id}            storage:write
//	DELETE /backups/jobs/{id}            storage:write
//	POST   /backups/jobs/{id}/report     storage:write
//
// The /backups routes answer 404 module_disabled while the backups module is
// switched off; storage pools and allocations are always available.
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermStorageRead)
	write := identity.Require(identity.PermStorageWrite)

	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.With(read).Get("/storage/summary", httpx.H(m.handleSummary))

		r.With(read).Get("/storage/pools", httpx.H(m.handleListPools))
		r.With(write).Post("/storage/pools", httpx.H(m.handleCreatePool))
		r.With(read).Get("/storage/pools/{id}", httpx.H(m.handleGetPool))
		r.With(write).Patch("/storage/pools/{id}", httpx.H(m.handleUpdatePool))
		r.With(write).Delete("/storage/pools/{id}", httpx.H(m.handleDeletePool))

		r.With(read).Get("/storage/allocations", httpx.H(m.handleListAllocations))
		r.With(write).Post("/storage/allocations", httpx.H(m.handleCreateAllocation))
		r.With(write).Patch("/storage/allocations/{id}", httpx.H(m.handleUpdateAllocation))
		r.With(write).Delete("/storage/allocations/{id}", httpx.H(m.handleDeleteAllocation))

		r.Group(func(r chi.Router) {
			r.Use(features.Gate(m.settings, features.Backups))
			m.registerBackupRoutes(r)
		})
	})
}

// registerBackupRoutes mounts the backup targets and jobs routes.
func (m *Module) registerBackupRoutes(r chi.Router) {
	read := identity.Require(identity.PermStorageRead)
	write := identity.Require(identity.PermStorageWrite)

	r.With(read).Get("/backups/targets", httpx.H(m.handleListTargets))
	r.With(write).Post("/backups/targets", httpx.H(m.handleCreateTarget))
	r.With(read).Get("/backups/targets/{id}", httpx.H(m.handleGetTarget))
	r.With(write).Patch("/backups/targets/{id}", httpx.H(m.handleUpdateTarget))
	r.With(write).Delete("/backups/targets/{id}", httpx.H(m.handleDeleteTarget))

	r.With(read).Get("/backups/jobs", httpx.H(m.handleListJobs))
	r.With(write).Post("/backups/jobs", httpx.H(m.handleCreateJob))
	r.With(read).Get("/backups/jobs/{id}", httpx.H(m.handleGetJob))
	r.With(write).Patch("/backups/jobs/{id}", httpx.H(m.handleUpdateJob))
	r.With(write).Delete("/backups/jobs/{id}", httpx.H(m.handleDeleteJob))
	r.With(write).Post("/backups/jobs/{id}/report", httpx.H(m.handleReportJob))
}
