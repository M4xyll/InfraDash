package telemetry

import (
	"net/http"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// handleAssetSmart serves GET /assets/{id}/smart: the SMART disks and the
// self-test history of one asset.
func (m *Module) handleAssetSmart(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	disks, tests, err := m.smartSnapshot(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, map[string]any{"disks": disks, "tests": tests})
	return nil
}

// smartTestRequest is the body of POST /assets/{id}/smart-tests.
type smartTestRequest struct {
	Device string `json:"device"`
	Type   string `json:"type"`
}

// handleRequestSmartTest serves POST /assets/{id}/smart-tests: it queues a
// SMART self-test the agent starts on its next report.
func (m *Module) handleRequestSmartTest(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in smartTestRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	var userID string
	if p := identity.FromContext(r.Context()); p != nil {
		userID = p.UserID
	}
	t, err := m.requestSmartTest(r.Context(), id, in.Device, in.Type, userID, m.now().UTC().Truncate(time.Second))
	if err != nil {
		return err
	}
	httpx.Created(w, t)
	return nil
}
