package system

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/db"
)

// handleMetrics serves GET /api/v1/metrics: a Prometheus exposition of the
// instance's health (assets, monitors, agents), authenticated with a bearer
// API token carrying metrics:read. Written by hand — the metric set is small
// and stable, and no client library is worth the dependency.
func (m *Module) handleMetrics(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), metricsQueryTimeout)
	defer cancel()

	var b strings.Builder
	fmt.Fprintf(&b, "# HELP infradash_build_info Build information.\n# TYPE infradash_build_info gauge\ninfradash_build_info{version=%s} 1\n", promQuote(m.version))

	statusCounts(ctx, m.q, &b, "infradash_assets", "status", "SELECT status, count(*) FROM assets GROUP BY status")
	statusCounts(ctx, m.q, &b, "infradash_monitors", "status", "SELECT status, count(*) FROM monitors GROUP BY status")
	statusCounts(ctx, m.q, &b, "infradash_agents", "state", `
		SELECT CASE WHEN `+db.AgentOnlineSQL("ag")+` THEN 'online' ELSE 'offline' END, count(*)
		FROM agents ag WHERE ag.status = 'active' GROUP BY 1`)

	// Per-monitor gauges: identity labels first, then the measured values.
	b.WriteString("# HELP infradash_monitor_up Whether the monitor is up (1) or down (0).\n# TYPE infradash_monitor_up gauge\n")
	b.WriteString("# HELP infradash_monitor_latency_milliseconds Latency of the last check.\n# TYPE infradash_monitor_latency_milliseconds gauge\n")
	b.WriteString("# HELP infradash_monitor_consecutive_failures Failed checks in a row.\n# TYPE infradash_monitor_consecutive_failures gauge\n")
	rows, err := m.q.Query(ctx, `
		SELECT mo.id, mo.name, mo.type, a.name, mo.status, mo.last_latency_ms, mo.consecutive_failures
		FROM monitors mo LEFT JOIN assets a ON a.id = mo.asset_id
		ORDER BY mo.name, mo.id`)
	if err == nil {
		var (
			id, name, typ, asset, status string
			latency                      *float32
			failures                     int
		)
		_, _ = pgx.ForEachRow(rows, []any{&id, &name, &typ, &asset, &status, &latency, &failures}, func() error {
			labels := fmt.Sprintf("monitor_id=%s,monitor=%s,type=%s,asset=%s",
				promQuote(id), promQuote(name), promQuote(typ), promQuote(asset))
			switch status {
			case "up", "down":
				v := 0.0
				if status == "up" {
					v = 1
				}
				fmt.Fprintf(&b, "infradash_monitor_up{%s} %v\n", labels, v)
			}
			if latency != nil {
				fmt.Fprintf(&b, "infradash_monitor_latency_milliseconds{%s} %v\n", labels, *latency)
			}
			fmt.Fprintf(&b, "infradash_monitor_consecutive_failures{%s} %d\n", labels, failures)
			return nil
		})
	} else if ctx.Err() == nil {
		return fmt.Errorf("metrics: %w", err)
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
	return nil
}

// statusCounts runs a "label, count" query and appends a gauge named name.
func statusCounts(ctx context.Context, q db.Querier, b *strings.Builder, name, label, query string) {
	b.WriteString(fmt.Sprintf("# HELP %s Number of %s per %s.\n# TYPE %s gauge\n", name, strings.TrimPrefix(name, "infradash_"), label, name))
	rows, err := q.Query(ctx, query)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var l string
		var n int64
		if err := rows.Scan(&l, &n); err != nil {
			return
		}
		fmt.Fprintf(b, "%s{%s=%s} %d\n", name, label, promQuote(l), n)
	}
}

// promQuote escapes and quotes a Prometheus label value.
func promQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}
