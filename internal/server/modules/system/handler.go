package system

import (
	"context"
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

type statusBody struct {
	Status string `json:"status"`
}

type versionBody struct {
	Version string `json:"version"`
}

// handleHealth reports that the process serves HTTP (liveness): it never
// touches dependencies so a database outage does not get the server killed.
func (m *Module) handleHealth(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, statusBody{Status: "ok"})
}

// handleReady reports whether the server can do useful work (database
// reachable within readyTimeout).
func (m *Module) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	if err := m.db.Ping(ctx); err != nil {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, statusBody{Status: "unavailable"})
		return
	}
	httpx.OK(w, statusBody{Status: "ok"})
}

func (m *Module) handleVersion(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, versionBody{Version: m.version})
}
