package notifications

import (
	"math"
	"net/http"
	"strconv"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleList serves GET /notifications/channels.
func (m *Module) handleList(w http.ResponseWriter, r *http.Request) error {
	items, err := m.listChannels(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleGet serves GET /notifications/channels/{id}.
func (m *Module) handleGet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	ch, err := m.getChannel(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, ch)
	return nil
}

// handleCreate serves POST /notifications/channels.
func (m *Module) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in createRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	ch, err := m.createChannel(r.Context(), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, ch)
	return nil
}

// handleUpdate serves PATCH /notifications/channels/{id}.
func (m *Module) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in patchRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	ch, err := m.updateChannel(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, ch)
	return nil
}

// handleDelete serves DELETE /notifications/channels/{id}.
func (m *Module) handleDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteChannel(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleTest serves POST /notifications/channels/{id}/test. A failed
// delivery is a 200 with ok=false: the request itself succeeded.
func (m *Module) handleTest(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if ok, wait := m.testLimiter.AllowOrRetry(id); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		return httpx.RateLimited()
	}
	res, err := m.testChannel(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, res)
	return nil
}
