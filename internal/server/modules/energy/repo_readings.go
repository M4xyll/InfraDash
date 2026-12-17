package energy

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/db"
)

// storeReading records a reading in one transaction: the raw sample, the
// energy slices integrated since the previous reading (added to their hours)
// and the source's status. The hour rows take the server's current location,
// which selects their tariff.
func storeReading(ctx context.Context, pool *pgxpool.Pool, assetID string, locationID *string,
	cur point, slices []hourSlice) error {
	return db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO energy_samples (asset_id, ts, watts) VALUES ($1, $2, $3)
			ON CONFLICT (asset_id, ts) DO UPDATE SET watts = EXCLUDED.watts`,
			assetID, cur.ts, cur.watts); err != nil {
			return err
		}
		for _, s := range slices {
			if _, err := tx.Exec(ctx, `
				INSERT INTO energy_hourly (asset_id, hour, location_id, wh, covered_seconds, max_watts)
				VALUES ($1, $2, $3, $4, LEAST($5::int, 3600), $6)
				ON CONFLICT (asset_id, hour) DO UPDATE SET
				    wh = energy_hourly.wh + EXCLUDED.wh,
				    covered_seconds = LEAST(energy_hourly.covered_seconds + EXCLUDED.covered_seconds, 3600),
				    max_watts = GREATEST(energy_hourly.max_watts, EXCLUDED.max_watts),
				    location_id = EXCLUDED.location_id`,
				assetID, s.hour, locationID, s.wh, int(math.Round(s.seconds)), cur.watts); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `
			UPDATE energy_sources
			   SET status = 'ok', last_error = '', last_reading_at = $2, last_watts = $3
			 WHERE asset_id = $1`, assetID, cur.ts, cur.watts)
		return err
	})
}

// storeError marks a source in error (the previous reading is kept).
func storeError(ctx context.Context, q db.Querier, assetID, msg string) error {
	_, err := q.Exec(ctx, `UPDATE energy_sources SET status = 'error', last_error = $2 WHERE asset_id = $1`,
		assetID, truncateError(msg))
	return err
}

// lastSample returns the newest stored reading of a server, so integration
// resumes across server restarts without losing the interval in between.
func lastSample(ctx context.Context, q db.Querier, assetID string) (point, bool, error) {
	var p point
	err := q.QueryRow(ctx, `SELECT ts, watts FROM energy_samples WHERE asset_id = $1 ORDER BY ts DESC LIMIT 1`,
		assetID).Scan(&p.ts, &p.watts)
	if db.IsNoRows(err) {
		return point{}, false, nil
	}
	return p, err == nil, err
}

// purgeOld deletes raw samples and hourly rows past their retention.
func purgeOld(ctx context.Context, q db.Querier, sampleCutoff, hourlyCutoff time.Time) (int64, int64, error) {
	s, err := q.Exec(ctx, `DELETE FROM energy_samples WHERE ts < $1`, sampleCutoff)
	if err != nil {
		return 0, 0, err
	}
	h, err := q.Exec(ctx, `DELETE FROM energy_hourly WHERE hour < $1`, hourlyCutoff)
	if err != nil {
		return s.RowsAffected(), 0, err
	}
	return s.RowsAffected(), h.RowsAffected(), nil
}
