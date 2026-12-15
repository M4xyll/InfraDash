package storage

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleListTargets serves GET /backups/targets.
func (m *Module) handleListTargets(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f := targetFilter{Q: httpx.QuerySearch(r), Page: page}
	if f.Type, err = httpx.QueryEnum(r, "type", targetTypes...); err != nil {
		return err
	}
	if f.Sort, err = querySort(r, targetSorts); err != nil {
		return err
	}
	items, total, err := listTargets(r.Context(), m.pool, f)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreateTarget serves POST /backups/targets.
func (m *Module) handleCreateTarget(w http.ResponseWriter, r *http.Request) error {
	var in createTargetRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	t, err := m.createTarget(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, t)
	return nil
}

// handleGetTarget serves GET /backups/targets/{id}.
func (m *Module) handleGetTarget(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	t, err := getTarget(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, t)
	return nil
}

// handleUpdateTarget serves PATCH /backups/targets/{id}.
func (m *Module) handleUpdateTarget(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateTargetRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	t, err := m.updateTarget(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, t)
	return nil
}

// handleDeleteTarget serves DELETE /backups/targets/{id}.
func (m *Module) handleDeleteTarget(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteTarget(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleListJobs serves GET /backups/jobs.
func (m *Module) handleListJobs(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f := jobFilter{Page: page}
	if f.TargetID, err = httpx.QueryUUID(r, "target_id"); err != nil {
		return err
	}
	if f.AssetID, err = httpx.QueryUUID(r, "asset_id"); err != nil {
		return err
	}
	if f.Status, err = httpx.QueryEnum(r, "status", backupStatuses...); err != nil {
		return err
	}
	items, total, err := listJobs(r.Context(), m.pool, f)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreateJob serves POST /backups/jobs.
func (m *Module) handleCreateJob(w http.ResponseWriter, r *http.Request) error {
	var in createJobRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	j, err := m.createJob(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, j)
	return nil
}

// handleGetJob serves GET /backups/jobs/{id}.
func (m *Module) handleGetJob(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	j, err := getJob(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, j)
	return nil
}

// handleUpdateJob serves PATCH /backups/jobs/{id}.
func (m *Module) handleUpdateJob(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateJobRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	j, err := m.updateJob(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, j)
	return nil
}

// handleDeleteJob serves DELETE /backups/jobs/{id}.
func (m *Module) handleDeleteJob(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteJob(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleReportJob serves POST /backups/jobs/{id}/report (backup scripts,
// typically with an API token holding storage:write).
func (m *Module) handleReportJob(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in reportJobRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	j, err := m.reportJob(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, j)
	return nil
}
