package energy

import (
	"net/http"
	"strconv"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// handleSummary serves GET /energy/summary.
func (m *Module) handleSummary(w http.ResponseWriter, r *http.Request) error {
	s, err := m.summary(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}

// handleDaily serves GET /energy/daily?month&asset_id.
func (m *Module) handleDaily(w http.ResponseWriter, r *http.Request) error {
	assetID, err := httpx.QueryUUID(r, "asset_id")
	if err != nil {
		return err
	}
	d, err := m.daily(r.Context(), r.URL.Query().Get("month"), assetID)
	if err != nil {
		return err
	}
	httpx.OK(w, d)
	return nil
}

// handleGetSource serves GET /energy/servers/{id}.
func (m *Module) handleGetSource(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	s, err := m.getSourceAPI(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}

// handlePutSource serves PUT /energy/servers/{id}.
func (m *Module) handlePutSource(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in sourceRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	s, err := m.putSource(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}

// handleDeleteSource serves DELETE /energy/servers/{id}.
func (m *Module) handleDeleteSource(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.removeSource(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleTestSource serves POST /energy/servers/{id}/test.
func (m *Module) handleTestSource(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.allowTest(w, r); err != nil {
		return err
	}
	res, err := m.testSource(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, res)
	return nil
}

// handleHistory serves GET /energy/servers/{id}/history?range.
func (m *Module) handleHistory(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	rng, span, err := httpx.QueryRange(r, "24h")
	if err != nil {
		return err
	}
	h, err := m.history(r.Context(), id, rng, span)
	if err != nil {
		return err
	}
	httpx.OK(w, h)
	return nil
}

// allowTest applies the per-user budget of test readings (429 with
// Retry-After beyond it).
func (m *Module) allowTest(w http.ResponseWriter, r *http.Request) error {
	key := "anonymous"
	if p := identity.FromContext(r.Context()); p != nil {
		key = p.UserID
	}
	ok, retry := m.tests.AllowOrRetry(key)
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Seconds()+0.999))))
		return httpx.RateLimited()
	}
	return nil
}

// --- PDUs -------------------------------------------------------------------

// handleListPDUs serves GET /energy/pdus.
func (m *Module) handleListPDUs(w http.ResponseWriter, r *http.Request) error {
	items, err := m.listPDUs(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleCreatePDU serves POST /energy/pdus.
func (m *Module) handleCreatePDU(w http.ResponseWriter, r *http.Request) error {
	var in pduRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, err := m.createPDU(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, p)
	return nil
}

// handleGetPDU serves GET /energy/pdus/{id}.
func (m *Module) handleGetPDU(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	p, err := m.getPDU(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, p)
	return nil
}

// handleUpdatePDU serves PATCH /energy/pdus/{id}.
func (m *Module) handleUpdatePDU(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in pduRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	p, err := m.updatePDU(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, p)
	return nil
}

// handleDeletePDU serves DELETE /energy/pdus/{id}.
func (m *Module) handleDeletePDU(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deletePDU(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleTestPDU serves POST /energy/pdus/{id}/test {outlet}.
func (m *Module) handleTestPDU(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Outlet int `json:"outlet"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := m.allowTest(w, r); err != nil {
		return err
	}
	res, err := m.testPDU(r.Context(), id, in.Outlet)
	if err != nil {
		return err
	}
	httpx.OK(w, res)
	return nil
}

// --- tariffs ----------------------------------------------------------------

// handleListTariffs serves GET /energy/tariffs?location_id (an id or "none").
func (m *Module) handleListTariffs(w http.ResponseWriter, r *http.Request) error {
	loc := r.URL.Query().Get("location_id")
	if loc != "" && loc != "none" {
		var err error
		if loc, err = httpx.QueryUUID(r, "location_id"); err != nil {
			return err
		}
	}
	items, err := m.listTariffs(r.Context(), loc)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleCreateTariff serves POST /energy/tariffs.
func (m *Module) handleCreateTariff(w http.ResponseWriter, r *http.Request) error {
	var in tariffRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	t, err := m.createTariff(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, t)
	return nil
}

// handleUpdateTariff serves PATCH /energy/tariffs/{id}.
func (m *Module) handleUpdateTariff(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in tariffRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	t, err := m.updateTariff(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, t)
	return nil
}

// handleDeleteTariff serves DELETE /energy/tariffs/{id}.
func (m *Module) handleDeleteTariff(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteTariff(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
