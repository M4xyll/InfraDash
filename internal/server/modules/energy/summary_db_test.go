package energy

import (
	"math"
	"net/http"
	"testing"
)

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// moneyIn returns the amount of a currency in a list (NaN when absent).
func moneyIn(list []Money, currency string) float64 {
	for _, m := range list {
		if m.Currency == currency {
			return m.Amount
		}
	}
	return math.NaN()
}

// The clock is 2026-04-16 00:00 UTC: 15 of April's 30 days elapsed.
func TestSummaryCostsAndForecast(t *testing.T) {
	e := newEnv(t)
	paris, nyc := e.location("Paris"), e.location("New York")
	p := e.asset("server", "paris-01", &paris, nil)
	n := e.asset("server", "nyc-01", &nyc, nil)
	u := e.asset("server", "nowhere-01", nil, nil)

	// Paris: 0.20 €/kWh, then 0.30 from April 10. New York: 0.10 $/kWh.
	e.exec(`INSERT INTO energy_tariffs (location_id, currency, price_per_kwh, effective_from) VALUES
	        ($1, 'EUR', 0.20, '2026-01-01'), ($1, 'EUR', 0.30, '2026-04-10'), ($2, 'USD', 0.10, '2026-01-01')`, paris, nyc)

	// paris-01: a steady 100 W since April 1, last read 30 s ago.
	e.exec(`INSERT INTO energy_sources (asset_id, type, config, status, last_reading_at, last_watts, created_at)
	        VALUES ($1, 'manual', '{"watts":100}', 'ok', '2026-04-15T23:59:30Z', 100, '2026-04-01T00:00:00Z')`, p)
	e.exec(`INSERT INTO energy_hourly (asset_id, hour, location_id, wh, covered_seconds)
	        SELECT $1, h, $2, 100, 3600 FROM generate_series('2026-04-01T00:00:00Z'::timestamptz,
	               '2026-04-15T23:00:00Z', interval '1 hour') h`, p, paris)
	// nyc-01: no source any more, 10 kWh used in March.
	e.exec(`INSERT INTO energy_hourly (asset_id, hour, location_id, wh, covered_seconds)
	        SELECT $1, h, $2, 1000, 3600 FROM generate_series('2026-03-05T00:00:00Z'::timestamptz,
	               '2026-03-05T09:00:00Z', interval '1 hour') h`, n, nyc)
	// nowhere-01: no location and no default tariff; added April 10, data
	// for the last two days only (50 W).
	e.exec(`INSERT INTO energy_sources (asset_id, type, config, created_at) VALUES ($1, 'manual', '{"watts":50}', '2026-04-10T00:00:00Z')`, u)
	e.exec(`INSERT INTO energy_hourly (asset_id, hour, wh, covered_seconds)
	        SELECT $1, h, 50, 3600 FROM generate_series('2026-04-14T00:00:00Z'::timestamptz,
	               '2026-04-15T23:00:00Z', interval '1 hour') h`, u)

	s := decode[Summary](t, e.call(http.MethodGet, "/api/v1/energy/summary", nil, http.StatusOK))
	near(t, "elapsed", s.Month.ElapsedPct, 50)
	if s.Live.Watts != 100 || s.Live.ServersReporting != 1 || s.Live.ServersConfigured != 2 {
		t.Errorf("live %+v", s.Live)
	}
	near(t, "mtd kWh", s.Energy.MonthToDateKWh, 36+2.4)
	near(t, "forecast kWh", s.Energy.ForecastKWh, 72+25.2)
	near(t, "last month kWh", s.Energy.LastMonthKWh, 10)
	near(t, "uncosted kWh", s.Energy.UncostedMonthToDateKWh, 2.4)

	if len(s.Costs) != 2 || s.Costs[0].Currency != "EUR" || s.Costs[1].Currency != "USD" {
		t.Fatalf("costs %+v", s.Costs)
	}
	eur, usd := s.Costs[0], s.Costs[1]
	// 216 h × 0.1 kWh × 0.20 + 144 h × 0.1 kWh × 0.30 = 4.32 + 4.32.
	near(t, "EUR mtd", eur.MonthToDate, 8.64)
	// + 360 remaining hours × 0.1 kWh at today's 0.30.
	near(t, "EUR forecast", eur.Forecast, 8.64+10.8)
	near(t, "EUR per hour", eur.CostPerHour, 0.03)
	near(t, "USD last month", usd.LastMonth, 1)
	near(t, "USD forecast", usd.Forecast, 0)

	if len(s.Servers) != 3 || s.Servers[0].Asset.ID != p {
		t.Fatalf("servers %+v", s.Servers)
	}
	ps := s.Servers[0]
	if ps.Watts == nil || *ps.Watts != 100 || ps.Tariff == nil || ps.Tariff.PricePerKWh != 0.3 || *ps.CoveragePct != 100 {
		t.Errorf("paris row %+v", ps)
	}
	near(t, "paris forecast cost", moneyIn(ps.ForecastCost, "EUR"), 19.44)
	near(t, "paris avg 24h", *ps.AvgWatts24h, 100)

	for _, row := range s.Servers[1:] {
		switch row.Asset.ID {
		case u:
			// Tracked since April 10: 504 h, 48 covered at 50 W, the rest
			// projected at the 7-day average.
			near(t, "nowhere forecast", row.ForecastKWh, 2.4+456*0.05)
			near(t, "nowhere coverage", *row.CoveragePct, 33.33) // rounded to 2 decimals
			if row.Tariff != nil || len(row.MonthToDateCost) != 0 || row.Watts != nil {
				t.Errorf("nowhere row %+v", row)
			}
		case n:
			if row.Source != nil || row.MonthToDateKWh != 0 || row.ForecastKWh != 0 {
				t.Errorf("nyc row %+v", row)
			}
			near(t, "nyc last month", moneyIn(row.LastMonthCost, "USD"), 1)
		default:
			t.Errorf("unexpected row %s", row.Asset.Name)
		}
	}

	// A back-dated default tariff prices the uncosted energy retroactively.
	e.exec(`INSERT INTO energy_tariffs (currency, price_per_kwh, effective_from) VALUES ('CHF', 0.5, '2026-01-01')`)
	s = decode[Summary](t, e.call(http.MethodGet, "/api/v1/energy/summary", nil, http.StatusOK))
	if s.Energy.UncostedMonthToDateKWh != 0 {
		t.Errorf("still uncosted: %v", s.Energy.UncostedMonthToDateKWh)
	}
	for _, c := range s.Costs {
		if c.Currency == "CHF" {
			near(t, "CHF mtd", c.MonthToDate, 1.2)
		}
	}

	d := decode[Daily](t, e.call(http.MethodGet, "/api/v1/energy/daily?month=2026-04", nil, http.StatusOK))
	if len(d.Days) != 30 || d.Days[8].Day != "2026-04-09" {
		t.Fatalf("days %d", len(d.Days))
	}
	near(t, "Apr 9 EUR", moneyIn(d.Days[8].Costs, "EUR"), 0.48)
	near(t, "Apr 10 EUR", moneyIn(d.Days[9].Costs, "EUR"), 0.72)
	near(t, "Apr 14 kWh", d.Days[13].KWh, 2.4+1.2)
	if d.Days[20].KWh != 0 || len(d.Days[20].Costs) != 0 {
		t.Errorf("future day %+v", d.Days[20])
	}
	near(t, "April total", d.TotalKWh, 38.4)
	e.call(http.MethodGet, "/api/v1/energy/daily?month=april", nil, http.StatusUnprocessableEntity)

	h := decode[PowerHistory](t, e.call(http.MethodGet, "/api/v1/energy/servers/"+p+"/history?range=7d", nil, http.StatusOK))
	if h.StepSeconds != 3600 || len(h.Points) != 24*7 || h.Points[0].Watts != 100 {
		t.Fatalf("history step %d, %d points, first %+v", h.StepSeconds, len(h.Points), h.Points[0])
	}
}

// A source created mid-hour is tracked from its creation, not from the
// start of the hour its first reading falls in. The clock is 00:00: the
// source was created at 23:30 and its readings covered the 30 minutes since.
func TestSummaryCoverageOfNewSource(t *testing.T) {
	e := newEnv(t)
	a := e.asset("server", "fresh-01", nil, nil)
	e.exec(`INSERT INTO energy_sources (asset_id, type, config, status, last_reading_at, last_watts, created_at)
	        VALUES ($1, 'manual', '{"watts":200}', 'ok', '2026-04-15T23:59:30Z', 200, '2026-04-15T23:30:00Z')`, a)
	e.exec(`INSERT INTO energy_hourly (asset_id, hour, wh, covered_seconds) VALUES ($1, '2026-04-15T23:00:00Z', 100, 1800)`, a)

	s := decode[Summary](t, e.call(http.MethodGet, "/api/v1/energy/summary", nil, http.StatusOK))
	if len(s.Servers) != 1 || s.Servers[0].CoveragePct == nil {
		t.Fatalf("servers %+v", s.Servers)
	}
	row := s.Servers[0]
	near(t, "coverage", *row.CoveragePct, 100)
	// Measured 0.1 kWh + the 15 remaining days at 200 W; nothing projected
	// for the half hour before the source existed.
	near(t, "forecast", row.ForecastKWh, 0.1+15*24*0.2)
}
