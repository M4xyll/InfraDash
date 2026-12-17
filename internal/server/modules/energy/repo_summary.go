package energy

import (
	"context"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
)

// tariffLateral picks the tariff in effect for an hour row h: the newest one
// of its location started by that UTC day, else the newest default one. It
// is shared by every priced query so they all agree.
const tariffLateral = `
LEFT JOIN LATERAL (
    SELECT t.currency, t.price_per_kwh::float8 AS price
      FROM energy_tariffs t
     WHERE (t.location_id = h.location_id OR t.location_id IS NULL)
       AND t.effective_from <= (h.hour AT TIME ZONE 'UTC')::date
     ORDER BY t.location_id IS NULL, t.effective_from DESC
     LIMIT 1
) t ON true`

// pricedAgg is the energy and cost of one server in one currency over a
// window ("" currency: hours no tariff covers).
type pricedAgg struct {
	AssetID   string
	Currency  string
	Wh        float64
	Covered   float64
	Cost      float64
	FirstHour time.Time
}

// pricedByAsset aggregates energy_hourly over [from, to) per server and
// currency.
func pricedByAsset(ctx context.Context, q db.Querier, from, to time.Time) ([]pricedAgg, error) {
	rows, err := q.Query(ctx, `
		SELECT h.asset_id, coalesce(t.currency, ''), sum(h.wh), sum(h.covered_seconds),
		       coalesce(sum(h.wh / 1000.0 * t.price), 0), min(h.hour)
		  FROM energy_hourly h `+tariffLateral+`
		 WHERE h.hour >= $1 AND h.hour < $2
		 GROUP BY h.asset_id, t.currency`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pricedAgg
	for rows.Next() {
		var a pricedAgg
		if err := rows.Scan(&a.AssetID, &a.Currency, &a.Wh, &a.Covered, &a.Cost, &a.FirstHour); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// energyAgg is the energy of one server over a window (for averages).
type energyAgg struct {
	Wh, Covered float64
}

// energyByAsset sums energy_hourly over [from, to) per server.
func energyByAsset(ctx context.Context, q db.Querier, from, to time.Time) (map[string]energyAgg, error) {
	rows, err := q.Query(ctx, `
		SELECT asset_id, sum(wh), sum(covered_seconds) FROM energy_hourly
		 WHERE hour >= $1 AND hour < $2 GROUP BY asset_id`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]energyAgg{}
	for rows.Next() {
		var id string
		var a energyAgg
		if err := rows.Scan(&id, &a.Wh, &a.Covered); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}

// serverInfo is a server shown in the summary with its current tariff.
type serverInfo struct {
	Ref      apitypes.AssetRef
	Location *apitypes.NamedRef
	Tariff   *TariffRef
}

// serverInfos loads the given servers with their location and the tariff in
// effect today for that location (else the default one).
func serverInfos(ctx context.Context, q db.Querier, ids []string, today time.Time) (map[string]serverInfo, error) {
	rows, err := q.Query(ctx, `
		SELECT a.id, a.kind, a.name, a.status, a.location_id, l.name,
		       t.id, t.currency, t.price, t.location_id, tl.name
		  FROM assets a
		  LEFT JOIN locations l ON l.id = a.location_id
		  LEFT JOIN LATERAL (
		      SELECT t.id, t.currency, t.price_per_kwh::float8 AS price, t.location_id
		        FROM energy_tariffs t
		       WHERE (t.location_id = a.location_id OR t.location_id IS NULL) AND t.effective_from <= $2
		       ORDER BY t.location_id IS NULL, t.effective_from DESC
		       LIMIT 1
		  ) t ON true
		  LEFT JOIN locations tl ON tl.id = t.location_id
		 WHERE a.id = ANY ($1)`, ids, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]serverInfo{}
	for rows.Next() {
		var (
			s                         serverInfo
			locID, locName            *string
			tID, tCur, tLocID, tLocNm *string
			tPrice                    *float64
		)
		if err := rows.Scan(&s.Ref.ID, &s.Ref.Kind, &s.Ref.Name, &s.Ref.Status, &locID, &locName,
			&tID, &tCur, &tPrice, &tLocID, &tLocNm); err != nil {
			return nil, err
		}
		s.Location = locationRef(locID, locName)
		if tID != nil {
			s.Tariff = &TariffRef{ID: *tID, Currency: *tCur, PricePerKWh: *tPrice, Location: locationRef(tLocID, tLocNm)}
		}
		out[s.Ref.ID] = s
	}
	return out, rows.Err()
}

// dailyRow is the energy and cost of one UTC day in one currency.
type dailyRow struct {
	Day      time.Time
	Currency string
	Wh       float64
	Cost     float64
}

// dailyPriced aggregates [from, to) per UTC day and currency, for one server
// or all (assetID empty).
func dailyPriced(ctx context.Context, q db.Querier, from, to time.Time, assetID string) ([]dailyRow, error) {
	rows, err := q.Query(ctx, `
		SELECT date_trunc('day', h.hour AT TIME ZONE 'UTC'), coalesce(t.currency, ''), sum(h.wh),
		       coalesce(sum(h.wh / 1000.0 * t.price), 0)
		  FROM energy_hourly h `+tariffLateral+`
		 WHERE h.hour >= $1 AND h.hour < $2 AND ($3 = '' OR h.asset_id::text = $3)
		 GROUP BY 1, t.currency
		 ORDER BY 1`, from, to, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dailyRow
	for rows.Next() {
		var d dailyRow
		if err := rows.Scan(&d.Day, &d.Currency, &d.Wh, &d.Cost); err != nil {
			return nil, err
		}
		d.Day = time.Date(d.Day.Year(), d.Day.Month(), d.Day.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, d)
	}
	return out, rows.Err()
}
