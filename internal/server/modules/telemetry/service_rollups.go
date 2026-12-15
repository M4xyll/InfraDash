package telemetry

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/settings"
)

const (
	// rollupGrace lets in-flight reports of a just-closed bucket land.
	rollupGrace = 30 * time.Second
	// rollupLookback is re-processed on every run (upserts make it
	// idempotent) to absorb a skipped or failed run.
	rollupLookback = 15 * time.Minute
	// rollupBackfill is caught up on the first run after start-up.
	rollupBackfill = 48 * time.Hour
	// rollupChunk bounds the work of one statement during a backfill.
	rollupChunk = time.Hour

	retentionBatch = 5000

	// Bounds of the retention settings, re-applied defensively.
	minRawRetentionHours    = 6
	maxRawRetentionHours    = 720
	minRollupRetentionDays  = 7
	maxRollupRetentionDays  = 1095
	rawRetentionSafetyRange = 10 * time.Minute
)

// rollupWindow returns the closed 5-minute buckets [from, to) to aggregate at
// now: the lookback window, or on the first run a backfill bounded by the raw
// retention (older samples may already be partly deleted).
func rollupWindow(now time.Time, first bool, rawRetention time.Duration) (time.Time, time.Time) {
	to := alignDown(now.Add(-rollupGrace), rollupStep)
	lookback := rollupLookback
	if first {
		lookback = min(rollupBackfill, rawRetention-rawRetentionSafetyRange)
	}
	from := alignDown(to.Add(-lookback), rollupStep)
	if !from.Before(to) {
		from = to.Add(-rollupStep)
	}
	return from, to
}

// rollupJob aggregates raw samples into metric_rollups every run.
type rollupJob struct {
	m    *Module
	done bool // first run (backfill) completed
}

func (j *rollupJob) run(ctx context.Context) error {
	from, to := rollupWindow(j.m.now().UTC(), !j.done, j.m.rawRetention())
	if _, err := j.m.rollupRange(ctx, from, to); err != nil {
		return err
	}
	j.done = true
	return nil
}

// rollupRange aggregates [from, to) in chunks; returns the rows written.
func (m *Module) rollupRange(ctx context.Context, from, to time.Time) (int64, error) {
	var total int64
	for start := from; start.Before(to); start = start.Add(rollupChunk) {
		end := start.Add(rollupChunk)
		if end.After(to) {
			end = to
		}
		n, err := m.repo.rollup(ctx, start, end)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (m *Module) rawRetention() time.Duration {
	h := min(max(m.settings.Int(settings.MetricsRawRetentionHours), minRawRetentionHours), maxRawRetentionHours)
	return time.Duration(h) * time.Hour
}

func (m *Module) rollupRetention() time.Duration {
	d := min(max(m.settings.Int(settings.MetricsRollupRetention), minRollupRetentionDays), maxRollupRetentionDays)
	return time.Duration(d) * 24 * time.Hour
}

// applyRetention deletes raw samples and rollups past their retention, in
// batches.
func (m *Module) applyRetention(ctx context.Context) error {
	now := m.now().UTC()
	raw, err := deleteInBatches(ctx, now.Add(-m.rawRetention()), m.repo.deleteSamplesBefore)
	if err != nil {
		return err
	}
	rolled, err := deleteInBatches(ctx, now.Add(-m.rollupRetention()), m.repo.deleteRollupsBefore)
	if err != nil {
		return err
	}
	if raw > 0 || rolled > 0 {
		m.log.InfoContext(ctx, "telemetry: metrics retention applied", "samples_deleted", raw, "rollups_deleted", rolled)
	}
	return nil
}

func deleteInBatches(ctx context.Context, cutoff time.Time,
	del func(context.Context, time.Time, int) (int64, error)) (int64, error) {
	var total int64
	for {
		n, err := del(ctx, cutoff, retentionBatch)
		total += n
		if err != nil || n < retentionBatch {
			return total, err
		}
	}
}
