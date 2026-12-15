package monitoring

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleList serves GET /monitors.
func (m *Module) handleList(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	assetID, err := httpx.QueryUUID(r, "asset_id")
	if err != nil {
		return err
	}
	status, err := httpx.QueryEnum(r, "status", monitorStatuses...)
	if err != nil {
		return err
	}
	typ, err := httpx.QueryEnum(r, "type", monitorTypes...)
	if err != nil {
		return err
	}
	f := monitorFilter{AssetID: assetID, Status: status, Type: typ, Q: httpx.QuerySearch(r)}
	items, total, err := listMonitors(r.Context(), m.pool, f, page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreate serves POST /monitors.
func (m *Module) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in createMonitorRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	mon, err := m.createMonitor(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, mon)
	return nil
}

// handleGet serves GET /monitors/{id}.
func (m *Module) handleGet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	mon, err := getMonitor(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, mon)
	return nil
}

// handleUpdate serves PATCH /monitors/{id}.
func (m *Module) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateMonitorRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	mon, err := m.updateMonitor(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, mon)
	return nil
}

// handleDelete serves DELETE /monitors/{id}.
func (m *Module) handleDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteMonitor(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleCheck serves POST /monitors/{id}/check.
func (m *Module) handleCheck(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	res, err := m.checkNow(r.Context(), id)
	if err != nil {
		var re *retryError
		if errors.As(err, &re) {
			w.Header().Set("Retry-After", strconv.Itoa(re.seconds))
		}
		return err
	}
	httpx.OK(w, res)
	return nil
}

// handleResults serves GET /monitors/{id}/results?range.
func (m *Module) handleResults(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	_, rng, err := httpx.QueryRange(r, "24h")
	if err != nil {
		return err
	}
	if _, err := loadMonitor(r.Context(), m.pool, id); err != nil {
		return err
	}
	to := m.now().UTC()
	from := to.Add(-rng)
	buckets, err := queryResultBuckets(r.Context(), m.pool, id, from, to, bucketSeconds(rng))
	if err != nil {
		return err
	}
	httpx.OK(w, buildResults(buckets))
	return nil
}
