package monitoring

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/settings"
)

const (
	retentionInterval     = time.Hour
	retentionInitialDelay = 3 * time.Minute // let start-up settle first
	retentionBatch        = 10000
	retentionTimeout      = 10 * time.Minute

	// Bounds of monitoring.results_retention_days, re-applied defensively.
	minRetentionDays = 1
	maxRetentionDays = 365
)

// resultsRetentionDays returns the configured retention, clamped.
func resultsRetentionDays(configured int64) int64 {
	return min(max(configured, minRetentionDays), maxRetentionDays)
}

// runRetention purges old results shortly after start-up, then hourly.
func (m *Module) runRetention(ctx context.Context) {
	timer := time.NewTimer(retentionInitialDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if _, err := m.purgeResults(ctx); err != nil && ctx.Err() == nil {
				m.log.Warn("monitoring: results retention purge failed", "err", err)
			}
			timer.Reset(retentionInterval)
		}
	}
}

// purgeResults deletes monitor results older than the retention period in
// batches (short transactions, no long table lock).
func (m *Module) purgeResults(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, retentionTimeout)
	defer cancel()
	days := resultsRetentionDays(m.settings.Int(settings.MonitoringResultRetention))
	cutoff := m.now().Add(-time.Duration(days) * 24 * time.Hour)
	var total int64
	for {
		n, err := purgeResultsBatch(ctx, m.pool, cutoff, retentionBatch)
		total += n
		if err != nil {
			return total, err
		}
		if n < retentionBatch {
			break
		}
	}
	if total > 0 {
		m.log.Info("monitoring: purged old monitor results", "count", total, "retention_days", days)
	}
	return total, nil
}
