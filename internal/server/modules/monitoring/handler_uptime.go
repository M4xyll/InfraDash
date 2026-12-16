package monitoring

import (
	"net/http"
	"strconv"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

const (
	// Bounds of the ?days query of GET /monitors/{id}/uptime.
	minUptimeDays = 7
	maxUptimeDays = 90
)

// UptimeDay is one calendar day (UTC) of a monitor's availability.
type UptimeDay struct {
	Date      string   `json:"date"` // "YYYY-MM-DD"
	Checks    int64    `json:"checks"`
	Down      int64    `json:"down"`
	UptimePct *float64 `json:"uptime_pct"` // null on a day without checks
}

// MonitorUptime is GET /monitors/{id}/uptime: a dense, gap-free series of
// days plus the overall uptime of the window (null without any data).
type MonitorUptime struct {
	Days      []UptimeDay `json:"days"`
	UptimePct *float64    `json:"uptime_pct"`
}

// handleUptime serves GET /monitors/{id}/uptime?days: per-day uptime for the
// heatmap of the monitor page. days is clamped to [7, 90] and to the
// configured results retention: older days are empty anyway.
func (m *Module) handleUptime(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	days := parseUptimeDays(r.URL.Query().Get("days"), maxUptimeDays)
	if retention := int(resultsRetentionDays(m.settings.Int(settings.MonitoringResultRetention))); days > retention {
		days = retention
	}
	if _, err := loadMonitor(r.Context(), m.pool, id); err != nil {
		return err
	}

	to := m.now().UTC()
	today := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	from := today.AddDate(0, 0, -(days - 1))
	rows, err := queryDailyUptime(r.Context(), m.pool, id, from, to)
	if err != nil {
		return err
	}
	byDay := make(map[string]uptimeDayRow, len(rows))
	for _, row := range rows {
		byDay[row.Day] = row
	}

	out := MonitorUptime{Days: make([]UptimeDay, 0, days)}
	var total, okTotal int64
	for i := 0; i < days; i++ {
		day := from.AddDate(0, 0, i)
		key := day.Format("2006-01-02")
		u := UptimeDay{Date: key}
		if row, ok := byDay[key]; ok {
			u.Checks, u.Down = row.Count, row.DownCnt
			total += row.Count
			okTotal += row.Count - row.DownCnt
			pct := 100 * float64(row.Count-row.DownCnt) / float64(row.Count)
			u.UptimePct = &pct
		}
		out.Days = append(out.Days, u)
	}
	if total > 0 {
		pct := 100 * float64(okTotal) / float64(total)
		out.UptimePct = &pct
	}
	httpx.OK(w, out)
	return nil
}

// parseUptimeDays reads the ?days query, clamped to [minUptimeDays, cap].
func parseUptimeDays(raw string, cap int) int {
	n, err := strconv.Atoi(raw)
	if err != nil {
		return cap
	}
	return min(max(n, minUptimeDays), cap)
}
