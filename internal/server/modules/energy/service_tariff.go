package energy

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// tariffSelect lists tariffs with the start of the next tariff of the same
// location (effective_to) and whether each is the one in effect today (UTC).
const tariffSelect = `
SELECT t.id, t.location_id, l.name, t.currency, t.price_per_kwh::float8, t.effective_from,
       t.next_from, t.notes, t.created_at, t.updated_at
  FROM (SELECT t.*, lead(t.effective_from) OVER (PARTITION BY t.location_id ORDER BY t.effective_from) AS next_from
          FROM energy_tariffs t) t
  LEFT JOIN locations l ON l.id = t.location_id`

func scanTariff(row pgx.Row, today time.Time) (Tariff, error) {
	var (
		t            Tariff
		locID, locNm *string
		from         time.Time
		next         *time.Time
	)
	err := row.Scan(&t.ID, &locID, &locNm, &t.Currency, &t.PricePerKWh, &from, &next, &t.Notes, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	t.Location = locationRef(locID, locNm)
	t.EffectiveFrom = from.Format(dateLayout)
	if next != nil {
		s := next.Format(dateLayout)
		t.EffectiveTo = &s
	}
	t.Current = !from.After(today) && (next == nil || next.After(today))
	return t, nil
}

func errTariffNotFound() error { return httpx.NotFound("Tariff") }

// utcToday is the current UTC date at midnight.
func (m *Module) utcToday() time.Time {
	n := m.now().UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// listTariffs returns the tariffs, default first then by location name, each
// location newest first. locationID filters (empty: all; "none": default).
func (m *Module) listTariffs(ctx context.Context, locationID string) ([]Tariff, error) {
	rows, err := m.pool.Query(ctx, tariffSelect+`
		 WHERE $1 = '' OR ($1 = 'none' AND t.location_id IS NULL) OR t.location_id::text = $1
		 ORDER BY t.location_id IS NOT NULL, lower(l.name), t.location_id, t.effective_from DESC`, locationID)
	if err != nil {
		return nil, err
	}
	today := m.utcToday()
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Tariff, error) { return scanTariff(r, today) })
}

func (m *Module) getTariff(ctx context.Context, id string) (Tariff, error) {
	t, err := scanTariff(m.pool.QueryRow(ctx, tariffSelect+` WHERE t.id = $1`, id), m.utcToday())
	if db.IsNoRows(err) {
		return Tariff{}, errTariffNotFound()
	}
	return t, err
}

// createTariff stores a tariff (location_id null or absent: default tariff).
func (m *Module) createTariff(ctx context.Context, in *tariffRequest) (Tariff, error) {
	v := httpx.NewValidator()
	row := tariffRow{ID: uuid.NewString(), LocationID: in.LocationID.Value}
	if row.LocationID != nil && *row.LocationID == "" {
		row.LocationID = nil
	}
	if row.LocationID != nil {
		v.UUID("location_id", *row.LocationID, false)
	}
	if in.Currency == nil {
		v.Add("currency", "is required")
	}
	if in.PricePerKWh == nil {
		v.Add("price_per_kwh", "is required")
	}
	in.apply(v, &row)
	if err := v.Err(); err != nil {
		return Tariff{}, err
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO energy_tariffs (id, location_id, currency, price_per_kwh, effective_from, notes)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		row.ID, row.LocationID, row.Currency, row.PricePerKWh, row.EffectiveFrom, row.Notes)
	if err := mapTariffError(err); err != nil {
		return Tariff{}, err
	}
	m.auditTariff(ctx, "energy.tariff.create", row, nil)
	return m.getTariff(ctx, row.ID)
}

// updateTariff changes a tariff; its location is fixed (create another one).
func (m *Module) updateTariff(ctx context.Context, id string, in *tariffRequest) (Tariff, error) {
	var row tariffRow
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT id, location_id, currency, price_per_kwh::float8, effective_from, notes
			  FROM energy_tariffs WHERE id = $1 FOR UPDATE`, id).
			Scan(&row.ID, &row.LocationID, &row.Currency, &row.PricePerKWh, &row.EffectiveFrom, &row.Notes)
		if db.IsNoRows(err) {
			return errTariffNotFound()
		}
		if err != nil {
			return err
		}
		v := httpx.NewValidator()
		if in.LocationID.Set && ptrString(in.LocationID.Value) != ptrString(row.LocationID) {
			v.Add("location_id", "cannot be changed: create a tariff for the other location")
		}
		in.apply(v, &row)
		if err := v.Err(); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE energy_tariffs SET currency = $2, price_per_kwh = $3, effective_from = $4, notes = $5,
			       updated_at = now()
			 WHERE id = $1`, row.ID, row.Currency, row.PricePerKWh, row.EffectiveFrom, row.Notes)
		return mapTariffError(err)
	})
	if err != nil {
		return Tariff{}, err
	}
	m.auditTariff(ctx, "energy.tariff.update", row, nil)
	return m.getTariff(ctx, id)
}

func (m *Module) deleteTariff(ctx context.Context, id string) error {
	var row tariffRow
	err := m.pool.QueryRow(ctx, `
		DELETE FROM energy_tariffs WHERE id = $1
		RETURNING id, location_id, currency, price_per_kwh::float8, effective_from, notes`, id).
		Scan(&row.ID, &row.LocationID, &row.Currency, &row.PricePerKWh, &row.EffectiveFrom, &row.Notes)
	if db.IsNoRows(err) {
		return errTariffNotFound()
	}
	if err != nil {
		return err
	}
	m.auditTariff(ctx, "energy.tariff.delete", row, nil)
	return nil
}

func mapTariffError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsUniqueViolation(err):
		return httpx.Conflict("This location already has a tariff starting on that date")
	case db.IsForeignKeyViolation(err):
		return httpx.FieldError("location_id", "is not a known location")
	}
	return err
}

func (m *Module) auditTariff(ctx context.Context, action string, t tariffRow, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["location_id"] = t.LocationID
	meta["currency"] = t.Currency
	meta["price_per_kwh"] = t.PricePerKWh
	meta["effective_from"] = t.EffectiveFrom.Format(dateLayout)
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "energy_tariff", TargetID: t.ID, Metadata: meta})
}
