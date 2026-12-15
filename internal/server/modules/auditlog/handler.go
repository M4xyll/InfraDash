package auditlog

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleList serves GET /audit (newest first, paginated).
func (m *Module) handleList(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f, err := parseFilter(r)
	if err != nil {
		return err
	}
	items, total, err := m.repo.list(r.Context(), f, page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}
