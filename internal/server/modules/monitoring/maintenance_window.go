package monitoring

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// Bounds of a window's fields (UTC minute-of-day arithmetic).
const (
	maxWindowName  = 100
	maxWindowCount = 100 // windows per asset
)

// MaintenanceWindow is a recurring weekly period during which an asset is
// expected to be worked on: the status engine evaluates it as "maintenance",
// so its downs raise neither problems nor notifications.
type MaintenanceWindow struct {
	ID              string            `json:"id"`
	Asset           apitypes.AssetRef `json:"asset"`
	Name            string            `json:"name"`
	Weekdays        []int             `json:"weekdays"` // 0 = Sunday .. 6 = Saturday
	StartMinute     int               `json:"start_minute"`
	DurationMinutes int               `json:"duration_minutes"`
	Enabled         bool              `json:"enabled"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// windowRequest is the body of POST /maintenance-windows and (with pointer
// fields) of PATCH /maintenance-windows/{id}.
type windowRequest struct {
	AssetID         *string `json:"asset_id"`
	Name            *string `json:"name"`
	Weekdays        []int   `json:"weekdays"`
	StartMinute     *int    `json:"start_minute"`
	DurationMinutes *int    `json:"duration_minutes"`
	Enabled         *bool   `json:"enabled"`
}

// windowConfig is the validated, complete state of a window.
type windowConfig struct {
	AssetID         string
	Name            string
	Weekdays        []int
	StartMinute     int
	DurationMinutes int
	Enabled         bool
}

// windowSelect joins the asset for the response refs.
const windowSelect = `
SELECT w.id, w.name, w.weekdays, w.start_minute, w.duration_minutes, w.enabled,
       w.created_at, w.updated_at,
       a.id, a.kind, a.name, a.status
FROM maintenance_windows w
JOIN assets a ON a.id = w.asset_id`

func scanWindow(row interface {
	Scan(dest ...any) error
}) (MaintenanceWindow, error) {
	var w MaintenanceWindow
	var assetID, assetKind, assetName, assetStatus string
	err := row.Scan(&w.ID, &w.Name, &w.Weekdays, &w.StartMinute, &w.DurationMinutes, &w.Enabled,
		&w.CreatedAt, &w.UpdatedAt, &assetID, &assetKind, &assetName, &assetStatus)
	if err != nil {
		return MaintenanceWindow{}, err
	}
	w.Asset = apitypes.AssetRef{ID: assetID, Kind: assetKind, Name: assetName, Status: assetStatus}
	return w, nil
}

// listWindows returns the windows of every asset, or one asset's when
// assetID is not nil.
func listWindows(ctx context.Context, q db.Querier, assetID *string) ([]MaintenanceWindow, error) {
	sql := windowSelect
	args := []any{}
	if assetID != nil {
		sql += ` WHERE w.asset_id = $1`
		args = append(args, *assetID)
	}
	sql += ` ORDER BY a.name, w.start_minute, w.id`
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MaintenanceWindow{}
	for rows.Next() {
		w, err := scanWindow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func getWindow(ctx context.Context, q db.Querier, id string) (MaintenanceWindow, error) {
	w, err := scanWindow(q.QueryRow(ctx, windowSelect+` WHERE w.id = $1`, id))
	if db.IsNoRows(err) {
		return MaintenanceWindow{}, httpx.NotFound("Maintenance window")
	}
	return w, err
}

// insertWindow stores a validated window.
func insertWindow(ctx context.Context, q db.Querier, c *windowConfig) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO maintenance_windows (asset_id, name, weekdays, start_minute, duration_minutes, enabled)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		c.AssetID, c.Name, c.Weekdays, c.StartMinute, c.DurationMinutes, c.Enabled).Scan(&id)
	return id, err
}

// updateWindow overwrites the editable fields of a window.
func updateWindow(ctx context.Context, q db.Querier, id string, c *windowConfig) error {
	_, err := q.Exec(ctx, `
		UPDATE maintenance_windows SET asset_id = $2, name = $3, weekdays = $4,
		       start_minute = $5, duration_minutes = $6, enabled = $7, updated_at = now()
		WHERE id = $1`,
		id, c.AssetID, c.Name, c.Weekdays, c.StartMinute, c.DurationMinutes, c.Enabled)
	return err
}

// deleteWindow removes a window; ok is false when it did not exist.
func deleteWindow(ctx context.Context, q db.Querier, id string) (bool, error) {
	tag, err := q.Exec(ctx, `DELETE FROM maintenance_windows WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// assetWindowCount bounds the number of windows per asset.
func assetWindowCount(ctx context.Context, q db.Querier, assetID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM maintenance_windows WHERE asset_id = $1`, assetID).Scan(&n)
	return n, err
}

// validateWindow normalises the request over base (empty on create) and
// returns the config to store.
func validateWindow(base windowConfig, in *windowRequest, create bool) (windowConfig, error) {
	v := httpx.NewValidator()
	c := base

	if create {
		if in.AssetID == nil || *in.AssetID == "" {
			v.Required("asset_id", "")
		} else {
			c.AssetID = *in.AssetID
		}
		c.Weekdays = []int{0, 1, 2, 3, 4, 5, 6}
		c.DurationMinutes = 60
		c.Enabled = true
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		v.Required("name", name)
		v.MaxLen("name", name, maxWindowName)
		v.NoControlChars("name", name, false)
		if v.Valid() {
			c.Name = name
		}
	} else if create {
		v.Required("name", "")
	}
	if in.Weekdays != nil {
		switch {
		case len(in.Weekdays) == 0:
			v.Add("weekdays", "must contain at least one day (0 = Sunday .. 6 = Saturday)")
		default:
			seen := make(map[int]bool, len(in.Weekdays))
			for _, d := range in.Weekdays {
				if d < 0 || d > 6 {
					v.Add("weekdays", "must only contain 0 (Sunday) to 6 (Saturday)")
					break
				}
				seen[d] = true
			}
			if v.Valid() {
				c.Weekdays = make([]int, 0, len(seen))
				for d := range seen {
					c.Weekdays = append(c.Weekdays, d)
				}
				slices.Sort(c.Weekdays)
			}
		}
	}
	if in.StartMinute != nil {
		v.IntBetween("start_minute", *in.StartMinute, 0, 1439)
		if v.Valid() {
			c.StartMinute = *in.StartMinute
		}
	} else if create {
		v.Required("start_minute", "")
	}
	if in.DurationMinutes != nil {
		v.IntBetween("duration_minutes", *in.DurationMinutes, 1, 1440)
		if v.Valid() {
			c.DurationMinutes = *in.DurationMinutes
		}
	}
	if in.Enabled != nil {
		c.Enabled = *in.Enabled
	}
	if err := v.Err(); err != nil {
		return windowConfig{}, err
	}
	return c, nil
}
