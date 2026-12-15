package monitoring

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// handleSummary serves GET /status/summary.
func (m *Module) handleSummary(w http.ResponseWriter, r *http.Request) error {
	s := StatusSummary{
		Assets:   zeroCounts(assetStatuses),
		Monitors: zeroCounts(monitorStatuses),
	}
	if err := loadStatusCounts(r.Context(), m.pool, &s); err != nil {
		return err
	}
	problems, err := listProblems(r.Context(), m.pool)
	if err != nil {
		return err
	}
	for i := range problems {
		if live, ok := m.live.Get(problems[i].ID); ok {
			problems[i].Live = &live
		}
	}
	if problems == nil {
		problems = []ProblemAsset{}
	}
	s.Problems = problems
	httpx.OK(w, s)
	return nil
}

// zeroCounts returns a counter map holding every key plus "total" at 0.
func zeroCounts(keys []string) map[string]int {
	out := make(map[string]int, len(keys)+1)
	for _, k := range keys {
		out[k] = 0
	}
	out["total"] = 0
	return out
}

// handleEvents serves GET /status/events.
func (m *Module) handleEvents(w http.ResponseWriter, r *http.Request) error {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	var f statusEventFilter
	if f.AssetID, err = httpx.QueryUUID(r, "asset_id"); err != nil {
		return err
	}
	if f.MonitorID, err = httpx.QueryUUID(r, "monitor_id"); err != nil {
		return err
	}
	if f.From, err = httpx.QueryTime(r, "from"); err != nil {
		return err
	}
	if f.To, err = httpx.QueryTime(r, "to"); err != nil {
		return err
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return httpx.FieldError("to", "must not be before from")
	}
	items, total, err := listStatusEvents(r.Context(), m.pool, f, page)
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewList(items, total, page))
	return nil
}
