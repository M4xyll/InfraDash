package ddos

import (
	"net/http"
	"strings"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// handleSummary serves GET /ddos/summary.
func (m *Module) handleSummary(w http.ResponseWriter, r *http.Request) error {
	s, err := m.summary(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, s)
	return nil
}

// handleListEvents serves GET /ddos/events?status&ip&asset_id&integration_id&from&to&limit&offset.
func (m *Module) handleListEvents(w http.ResponseWriter, r *http.Request) error {
	f, err := parseEventFilter(r)
	if err != nil {
		return err
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, total, err := listEvents(r.Context(), m.db, f, page, m.now().UTC())
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// handleGetEvent serves GET /ddos/events/{id}.
func (m *Module) handleGetEvent(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	ev, err := getEvent(r.Context(), m.db, id, m.now().UTC())
	if db.IsNoRows(err) {
		return httpx.NotFound("DDoS event")
	}
	if err != nil {
		return err
	}
	httpx.OK(w, ev)
	return nil
}

// handleListIPs serves GET /ddos/ips?integration_id&under_attack&limit&offset.
func (m *Module) handleListIPs(w http.ResponseWriter, r *http.Request) error {
	var (
		f   ipFilter
		err error
	)
	if f.IntegrationID, err = httpx.QueryUUID(r, "integration_id"); err != nil {
		return err
	}
	if f.UnderAttack, err = httpx.QueryBool(r, "under_attack"); err != nil {
		return err
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, total, err := listProtectedIPs(r.Context(), m.db, f, page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}

// parseEventFilter validates the event list query parameters.
func parseEventFilter(r *http.Request) (eventFilter, error) {
	var (
		f   eventFilter
		err error
	)
	if f.Status, err = httpx.QueryEnum(r, "status", StatusActive, StatusEnded); err != nil {
		return f, err
	}
	if ip := strings.TrimSpace(r.URL.Query().Get("ip")); ip != "" {
		prefix, perr := parseAddrOrPrefix(ip)
		if perr != nil {
			return f, httpx.FieldError("ip", "must be an IP address or CIDR block")
		}
		f.IP = prefix.String()
	}
	if f.AssetID, err = httpx.QueryUUID(r, "asset_id"); err != nil {
		return f, err
	}
	if f.IntegrationID, err = httpx.QueryUUID(r, "integration_id"); err != nil {
		return f, err
	}
	if f.From, err = httpx.QueryTime(r, "from"); err != nil {
		return f, err
	}
	if f.To, err = httpx.QueryTime(r, "to"); err != nil {
		return f, err
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return f, httpx.FieldError("to", "must not be before from")
	}
	return f, nil
}
