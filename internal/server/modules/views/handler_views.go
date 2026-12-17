package views

import (
	"net/http"

	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// handleOverview serves GET /overview.
func (m *Module) handleOverview(w http.ResponseWriter, r *http.Request) error {
	o, err := m.overview(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, o)
	return nil
}

// handleSearch serves GET /search. Categories the caller cannot read are
// skipped rather than refused, so the endpoint only needs authentication.
func (m *Module) handleSearch(w http.ResponseWriter, r *http.Request) error {
	scope := scopeFor(identity.FromContext(r.Context()))
	// Backup targets are not searched while the backups module is off.
	scope.BackupTargets = scope.BackupTargets && features.Enabled(m.settings, features.Backups)
	q, err := parseSearchQuery(r.URL.Query(), scope)
	if err != nil {
		return err
	}
	items, err := m.search(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}
