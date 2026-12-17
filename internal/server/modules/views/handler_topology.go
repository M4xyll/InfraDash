package views

import (
	"net/http"

	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// handleGraph serves GET /topology/graph.
func (m *Module) handleGraph(w http.ResponseWriter, r *http.Request) error {
	opts, err := parseGraphOptions(r.URL.Query())
	// Backup targets are not drawn while the backups module is off.
	opts.Backups = opts.Backups && features.Enabled(m.settings, features.Backups)
	if err != nil {
		return err
	}
	graph, err := m.topologyGraph(r.Context(), opts)
	if err != nil {
		return err
	}
	httpx.OK(w, graph)
	return nil
}

// handleListLayouts serves GET /topology/layouts.
func (m *Module) handleListLayouts(w http.ResponseWriter, r *http.Request) error {
	items, err := listLayouts(r.Context(), m.pool)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleCreateLayout serves POST /topology/layouts.
func (m *Module) handleCreateLayout(w http.ResponseWriter, r *http.Request) error {
	var in layoutRequest
	if err := httpx.DecodeJSONLimit(w, r, &in, layoutBodyMax); err != nil {
		return err
	}
	layout, err := m.createLayout(r.Context(), identity.FromContext(r.Context()), &in)
	if err != nil {
		return err
	}
	httpx.Created(w, layout)
	return nil
}

// handleGetLayout serves GET /topology/layouts/{id}.
func (m *Module) handleGetLayout(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	layout, err := m.layout(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, layout)
	return nil
}

// handleReplaceLayout serves PUT /topology/layouts/{id} (full replace).
func (m *Module) handleReplaceLayout(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in layoutRequest
	if err := httpx.DecodeJSONLimit(w, r, &in, layoutBodyMax); err != nil {
		return err
	}
	layout, err := m.replaceLayout(r.Context(), id, &in)
	if err != nil {
		return err
	}
	httpx.OK(w, layout)
	return nil
}

// handleDeleteLayout serves DELETE /topology/layouts/{id}.
func (m *Module) handleDeleteLayout(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.deleteLayout(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
