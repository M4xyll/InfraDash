package settingsapi

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
)

func (m *Module) handleGet(w http.ResponseWriter, r *http.Request) error {
	httpx.OK(w, m.settings.All())
	return nil
}

func (m *Module) handleGetPublic(w http.ResponseWriter, r *http.Request) error {
	httpx.OK(w, m.settings.Public())
	return nil
}

// handlePatch applies a partial update atomically (unknown keys and
// out-of-range values are rejected with 422 by the store, nothing is written)
// and returns the full settings.
func (m *Module) handlePatch(w http.ResponseWriter, r *http.Request) error {
	var patch map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &patch); err != nil {
		return err
	}
	if len(patch) == 0 {
		// Nothing to change: not a mutation, so no audit entry.
		httpx.OK(w, m.settings.All())
		return nil
	}
	updated, err := m.settings.Update(r.Context(), patch)
	if err != nil {
		return err
	}
	m.audit.Log(r.Context(), audit.Entry{
		Action:     "settings.update",
		TargetType: "settings",
		// Keys only: values may be sensitive (URLs) and are visible in the UI.
		Metadata: map[string]any{"keys": changedKeys(patch)},
	})
	httpx.OK(w, updated)
	return nil
}

// changedKeys returns the sorted keys of a patch.
func changedKeys(patch map[string]json.RawMessage) []string {
	return slices.Sorted(maps.Keys(patch))
}
