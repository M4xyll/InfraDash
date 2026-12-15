package views

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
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
	q, err := parseSearchQuery(r.URL.Query(), scopeFor(identity.FromContext(r.Context())))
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
