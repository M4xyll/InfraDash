package integrations

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/publicurl"
)

// webhookBase resolves the public base URL used in webhook_url.
func (m *Module) webhookBase(r *http.Request) string {
	base, _ := publicurl.Resolve(r, m.cfg, m.settings)
	return base
}

// handleListTypes serves GET /integrations/types.
func (m *Module) handleListTypes(w http.ResponseWriter, _ *http.Request) error {
	httpx.OK(w, httpx.NewItems(m.reg.defs()))
	return nil
}

// handleList serves GET /integrations.
func (m *Module) handleList(w http.ResponseWriter, r *http.Request) error {
	items, err := m.list(r.Context(), m.webhookBase(r))
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleCreate serves POST /integrations.
func (m *Module) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in createRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	it, err := m.create(r.Context(), &in, m.webhookBase(r))
	if err != nil {
		return err
	}
	httpx.Created(w, it)
	return nil
}

// handleGet serves GET /integrations/{id}.
func (m *Module) handleGet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	it, err := m.get(r.Context(), id, m.webhookBase(r))
	if err != nil {
		return err
	}
	httpx.OK(w, it)
	return nil
}

// handleUpdate serves PATCH /integrations/{id}.
func (m *Module) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in updateRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	it, err := m.update(r.Context(), id, &in, m.webhookBase(r))
	if err != nil {
		return err
	}
	httpx.OK(w, it)
	return nil
}

// handleDelete serves DELETE /integrations/{id}.
func (m *Module) handleDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.remove(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleTest serves POST /integrations/{id}/test.
func (m *Module) handleTest(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	res, err := m.test(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, testResultOf(res))
	return nil
}

// handleSync serves POST /integrations/{id}/sync.
func (m *Module) handleSync(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	res, err := m.syncNow(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, res)
	return nil
}
