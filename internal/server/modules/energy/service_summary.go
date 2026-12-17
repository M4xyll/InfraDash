package energy

import (
	"context"
	"sort"
	"strings"
	"time"
)

// moneyAcc accumulates amounts per currency.
type moneyAcc map[string]float64

func (a moneyAcc) add(currency string, amount float64) {
	if currency != "" {
		a[currency] += amount
	}
}

// list returns the amounts sorted by currency (never nil).
func (a moneyAcc) list() []Money {
	out := make([]Money, 0, len(a))
	for c, v := range a {
		out = append(out, Money{Currency: c, Amount: round(v, moneyDecimals)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// windowAgg is the energy of one server over a window, all currencies.
type windowAgg struct {
	wh, covered, uncostedWh float64
	first                   *time.Time
	costs                   moneyAcc
}

// byAsset folds per-currency rows into one aggregate per server.
func byAsset(rows []pricedAgg) map[string]*windowAgg {
	out := map[string]*windowAgg{}
	for _, r := range rows {
		a := out[r.AssetID]
		if a == nil {
			a = &windowAgg{costs: moneyAcc{}}
			out[r.AssetID] = a
		}
		a.wh += r.Wh
		a.covered += r.Covered
		if r.Currency == "" {
			a.uncostedWh += r.Wh
		} else {
			a.costs.add(r.Currency, r.Cost)
		}
		if a.first == nil || r.FirstHour.Before(*a.first) {
			first := r.FirstHour
			a.first = &first
		}
	}
	return out
}

// summary computes GET /energy/summary.
func (m *Module) summary(ctx context.Context) (Summary, error) {
	now := m.now().UTC()
	month := monthOf(now)
	prev := month.previous()

	sources, err := listSources(ctx, m.pool)
	if err != nil {
		return Summary{}, err
	}
	mtdRows, err := pricedByAsset(ctx, m.pool, month.start, month.end)
	if err != nil {
		return Summary{}, err
	}
	lastRows, err := pricedByAsset(ctx, m.pool, prev.start, prev.end)
	if err != nil {
		return Summary{}, err
	}
	week, err := energyByAsset(ctx, m.pool, now.Add(-7*24*time.Hour), now)
	if err != nil {
		return Summary{}, err
	}
	day, err := energyByAsset(ctx, m.pool, now.Add(-24*time.Hour), now)
	if err != nil {
		return Summary{}, err
	}
	mtd, last := byAsset(mtdRows), byAsset(lastRows)

	bySource := map[string]sourceRow{}
	ids := []string{}
	for _, s := range sources {
		bySource[s.AssetID] = s
		ids = append(ids, s.AssetID)
	}
	// Servers whose source was removed still count for the months they consumed in.
	seen := map[string]bool{}
	for _, agg := range []map[string]*windowAgg{mtd, last} {
		for id := range agg {
			if _, ok := bySource[id]; !ok && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	infos, err := serverInfos(ctx, m.pool, ids, m.utcToday())
	if err != nil {
		return Summary{}, err
	}

	out := Summary{
		GeneratedAt: now,
		Month:       SummaryMonth{Start: month.start, End: month.end, ElapsedPct: round(month.elapsedPct(now), pctDecimals)},
		Servers:     make([]ServerEnergy, 0, len(ids)),
	}
	totals := map[string]*CurrencyTotals{}
	total := func(c string) *CurrencyTotals {
		if totals[c] == nil {
			totals[c] = &CurrencyTotals{Currency: c}
		}
		return totals[c]
	}
	var mtdWh, forecastWh, lastWh, uncostedWh float64

	for _, id := range ids {
		info, ok := infos[id]
		if !ok {
			continue // deleted meanwhile
		}
		src, hasSource := bySource[id]
		row := ServerEnergy{
			Asset: info.Ref, Location: info.Location, Tariff: info.Tariff,
			MonthToDateCost: []Money{}, ForecastCost: []Money{}, LastMonthCost: []Money{},
		}
		var live *float64
		if hasSource {
			row.Source = &SourceBrief{
				Type: src.Type, Enabled: src.Enabled, Status: apiStatus(src), LastError: src.LastError,
				LastReadingAt: src.LastReadingAt, PollIntervalSeconds: src.PollInterval,
			}
			if src.Enabled {
				out.Live.ServersConfigured++
				if src.Status == statusError {
					out.Live.Errors++
				}
			}
			live = freshWatts(src, now)
		}
		row.Watts = roundPtr(live, wattsDecimals)
		if d, ok := day[id]; ok {
			row.AvgWatts24h = roundPtr(averageWatts(d.Wh, d.Covered, nil), wattsDecimals)
		}

		cur := mtd[id]
		if cur == nil {
			cur = &windowAgg{costs: moneyAcc{}}
		}
		in := forecastInput{now: now, month: month, measuredWh: cur.wh, coveredSeconds: cur.covered}
		if hasSource && src.Enabled {
			// Hourly rows only know the hour of a reading: energy from before
			// the source's creation hour (a source removed and configured
			// again) moves the start back, the creation hour itself does not —
			// otherwise a new source would count the minutes before it
			// existed as missing readings.
			from := src.CreatedAt
			if cur.first != nil && cur.first.Before(src.CreatedAt.Truncate(time.Hour)) {
				from = *cur.first
			}
			in.trackedFrom = &from
			w := week[id]
			in.avgWatts = averageWatts(w.Wh, w.Covered, live)
		}
		fc := forecast(in)
		row.MonthToDateKWh = round(cur.wh/1000, kwhDecimals)
		row.ForecastKWh = round(fc.forecastWh/1000, kwhDecimals)
		row.CoveragePct = roundPtr(fc.coveragePct, pctDecimals)

		forecastCosts := moneyAcc{}
		for c, v := range cur.costs {
			forecastCosts.add(c, v)
		}
		if t := info.Tariff; t != nil {
			forecastCosts.add(t.Currency, fc.projectedWh/1000*t.PricePerKWh)
			if live != nil {
				perHour := *live / 1000 * t.PricePerKWh
				row.CostPerHour = &Money{Currency: t.Currency, Amount: round(perHour, moneyDecimals)}
				total(t.Currency).CostPerHour += perHour
			}
		}
		row.MonthToDateCost = cur.costs.list()
		row.ForecastCost = forecastCosts.list()
		for c, v := range cur.costs {
			total(c).MonthToDate += v
		}
		for c, v := range forecastCosts {
			total(c).Forecast += v
		}
		if l := last[id]; l != nil {
			row.LastMonthKWh = round(l.wh/1000, kwhDecimals)
			row.LastMonthCost = l.costs.list()
			for c, v := range l.costs {
				total(c).LastMonth += v
			}
			lastWh += l.wh
		}

		if live != nil {
			out.Live.Watts += *live
			out.Live.ServersReporting++
		}
		mtdWh += cur.wh
		forecastWh += fc.forecastWh
		uncostedWh += cur.uncostedWh
		out.Servers = append(out.Servers, row)
	}

	out.Live.Watts = round(out.Live.Watts, wattsDecimals)
	out.Energy = SummaryEnergy{
		MonthToDateKWh: round(mtdWh/1000, kwhDecimals), ForecastKWh: round(forecastWh/1000, kwhDecimals),
		LastMonthKWh: round(lastWh/1000, kwhDecimals), UncostedMonthToDateKWh: round(uncostedWh/1000, kwhDecimals),
	}
	out.Costs = make([]CurrencyTotals, 0, len(totals))
	for _, t := range totals {
		out.Costs = append(out.Costs, CurrencyTotals{
			Currency: t.Currency, CostPerHour: round(t.CostPerHour, moneyDecimals),
			MonthToDate: round(t.MonthToDate, moneyDecimals), Forecast: round(t.Forecast, moneyDecimals),
			LastMonth: round(t.LastMonth, moneyDecimals),
		})
	}
	sort.Slice(out.Costs, func(i, j int) bool { return out.Costs[i].Currency < out.Costs[j].Currency })
	sortServers(out.Servers)
	return out, nil
}

// freshWatts is the last reading of an enabled source that is recent enough
// to describe the present (within the integration gap), else nil.
func freshWatts(s sourceRow, now time.Time) *float64 {
	if !s.Enabled || s.Status != statusOK || s.LastReadingAt == nil || s.LastWatts == nil {
		return nil
	}
	if now.Sub(*s.LastReadingAt) > maxGap(s.interval()) {
		return nil
	}
	w := *s.LastWatts
	return &w
}

// sortServers orders the summary: highest live draw first, servers without
// a live reading after, then by name.
func sortServers(rows []ServerEnergy) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].Watts, rows[j].Watts
		switch {
		case a != nil && b != nil && *a != *b:
			return *a > *b
		case (a == nil) != (b == nil):
			return a != nil
		}
		return strings.ToLower(rows[i].Asset.Name) < strings.ToLower(rows[j].Asset.Name)
	})
}
