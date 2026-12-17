package energy

import (
	"context"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

// historySteps is the chart resolution per range. Short ranges come from the
// raw readings (a reading per minute by default), long ones from the hourly
// energy (average power = energy / covered time).
var historySteps = map[string]time.Duration{
	"1h": time.Minute, "6h": 5 * time.Minute, "24h": 15 * time.Minute,
	"7d": time.Hour, "30d": 3 * time.Hour,
}

// history returns the power chart of a server. Bins without a reading are
// left out (a gap in the chart).
func (m *Module) history(ctx context.Context, assetID, rng string, span time.Duration) (PowerHistory, error) {
	if _, err := getAsset(ctx, m.pool, assetID); err != nil {
		return PowerHistory{}, err
	}
	step := historySteps[rng]
	now := m.now().UTC()
	from := now.Add(-span)
	out := PowerHistory{AssetID: assetID, Range: rng, StepSeconds: int(step.Seconds()), Points: []PowerPoint{}}

	var sql string
	if step < time.Hour {
		sql = `
			SELECT date_bin($3::int * interval '1 second', ts, TIMESTAMPTZ '2000-01-01 00:00:00+00') AS b, avg(watts)
			  FROM energy_samples WHERE asset_id = $1 AND ts >= $2
			 GROUP BY b ORDER BY b`
	} else {
		sql = `
			SELECT date_bin($3::int * interval '1 second', hour, TIMESTAMPTZ '2000-01-01 00:00:00+00') AS b,
			       sum(wh) / sum(covered_seconds) * 3600
			  FROM energy_hourly WHERE asset_id = $1 AND hour >= $2 AND covered_seconds > 0
			 GROUP BY b ORDER BY b`
	}
	rows, err := m.pool.Query(ctx, sql, assetID, from, int(step.Seconds()))
	if err != nil {
		return PowerHistory{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var p PowerPoint
		if err := rows.Scan(&p.TS, &p.Watts); err != nil {
			return PowerHistory{}, err
		}
		p.Watts = round(p.Watts, wattsDecimals)
		out.Points = append(out.Points, p)
	}
	return out, rows.Err()
}

// daily returns the energy and cost of every UTC day of a month ("YYYY-MM",
// default: the current month), for one server or all.
func (m *Module) daily(ctx context.Context, monthParam, assetID string) (Daily, error) {
	now := m.now().UTC()
	month := monthOf(now)
	if monthParam != "" {
		t, err := time.Parse("2006-01", monthParam)
		if err != nil || t.Year() < 2000 || t.Year() > 9999 {
			return Daily{}, httpx.FieldError("month", "must be a month (YYYY-MM)")
		}
		month = monthOf(t)
	}
	rows, err := dailyPriced(ctx, m.pool, month.start, month.end, assetID)
	if err != nil {
		return Daily{}, err
	}
	out := Daily{Month: month.start.Format("2006-01"), Days: []DayEnergy{}, Costs: []Money{}}
	if assetID != "" {
		out.AssetID = &assetID
	}
	type dayAcc struct {
		wh    float64
		costs moneyAcc
	}
	days := map[time.Time]*dayAcc{}
	totalCosts := moneyAcc{}
	var totalWh float64
	for _, r := range rows {
		d := days[r.Day]
		if d == nil {
			d = &dayAcc{costs: moneyAcc{}}
			days[r.Day] = d
		}
		d.wh += r.Wh
		d.costs.add(r.Currency, r.Cost)
		totalCosts.add(r.Currency, r.Cost)
		totalWh += r.Wh
	}
	for d := month.start; d.Before(month.end); d = d.AddDate(0, 0, 1) {
		e := DayEnergy{Day: d.Format(dateLayout), Costs: []Money{}}
		if acc := days[d]; acc != nil {
			e.KWh = round(acc.wh/1000, kwhDecimals)
			e.Costs = acc.costs.list()
		}
		out.Days = append(out.Days, e)
	}
	out.TotalKWh = round(totalWh/1000, kwhDecimals)
	out.Costs = totalCosts.list()
	return out, nil
}

// Retention purge timing.
const purgeInterval = time.Hour

// runPurge deletes old samples and hourly rows every hour until ctx ends.
// Raw readings follow metrics.raw_retention_hours like the other raw
// samples; hourly energy follows energy.hourly_retention_days.
func (m *Module) runPurge(ctx context.Context) {
	t := time.NewTicker(purgeInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := m.now()
		raw := time.Duration(m.settings.Int(settings.MetricsRawRetentionHours)) * time.Hour
		hourly := time.Duration(m.settings.Int(settings.EnergyHourlyRetention)) * 24 * time.Hour
		pctx, cancel := context.WithTimeout(ctx, time.Minute)
		s, h, err := purgeOld(pctx, m.pool, now.Add(-raw), now.Add(-hourly))
		cancel()
		if err != nil {
			m.log.Warn("energy: retention purge", "err", err)
		} else if s+h > 0 {
			m.log.Debug("energy: retention purge", "samples", s, "hours", h)
		}
	}
}
