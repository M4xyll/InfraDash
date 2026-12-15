package storage

import (
	"net/http"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

// querySort reads the "sort" parameter against an allow-list.
func querySort(r *http.Request, allowed map[string]string) (string, error) {
	sort := strings.TrimSpace(r.URL.Query().Get("sort"))
	if _, ok := allowed[sort]; !ok {
		return "", httpx.FieldError("sort", "is not a supported sort order")
	}
	return sort, nil
}

// handleSummary serves GET /storage/summary.
func (m *Module) handleSummary(w http.ResponseWriter, r *http.Request) error {
	s, err := m.summary(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}

// handleListPools serves GET /storage/pools.
func (m *Module) handleListPools(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f := poolFilter{Q: httpx.QuerySearch(r), Page: page}
	if f.AssetID, err = httpx.QueryUUID(r, "asset_id"); err != nil {
		return err
	}
	if f.LocationID, err = httpx.QueryUUID(r, "location_id"); err != nil {
		return err
	}
	if f.Type, err = httpx.QueryEnum(r, "type", poolTypes...); err != nil {
		return err
	}
	if f.Source, err = httpx.QueryEnum(r, "source", sources...); err != nil {
		return err
	}
	if f.Sort, err = querySort(r, poolSorts); err != nil {
		return err
	}
	items, total, err := listPools(r.Context(), m.pool, f)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreatePool serves POST /storage/pools.
func (m *Module) handleCreatePool(w http.ResponseWriter, r *http.Request) error {
	var in createPoolRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, err := m.createPool(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, p)
	return nil
}

// handleGetPool serves GET /storage/pools/{id}.
func (m *Module) handleGetPool(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	p, err := getPool(r.Context(), m.pool, id)
	if err != nil {
		return err
	}
	httpx.OK(w, p)
	return nil
}

// handleUpdatePool serves PATCH /storage/pools/{id}.
func (m *Module) handleUpdatePool(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updatePoolRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, err := m.updatePool(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, p)
	return nil
}

// handleDeletePool serves DELETE /storage/pools/{id}.
func (m *Module) handleDeletePool(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deletePool(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleListAllocations serves GET /storage/allocations.
func (m *Module) handleListAllocations(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f := allocationFilter{Page: page}
	if f.PoolID, err = httpx.QueryUUID(r, "pool_id"); err != nil {
		return err
	}
	if f.AssetID, err = httpx.QueryUUID(r, "asset_id"); err != nil {
		return err
	}
	items, total, err := listAllocations(r.Context(), m.pool, f)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleCreateAllocation serves POST /storage/allocations.
func (m *Module) handleCreateAllocation(w http.ResponseWriter, r *http.Request) error {
	var in createAllocationRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	a, err := m.createAllocation(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, a)
	return nil
}

// handleUpdateAllocation serves PATCH /storage/allocations/{id}.
func (m *Module) handleUpdateAllocation(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateAllocationRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	a, err := m.updateAllocation(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, a)
	return nil
}

// handleDeleteAllocation serves DELETE /storage/allocations/{id}.
func (m *Module) handleDeleteAllocation(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteAllocation(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
