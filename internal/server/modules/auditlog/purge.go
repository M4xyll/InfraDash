package auditlog

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/settings"
)

const (
	purgeInterval     = 24 * time.Hour
	purgeInitialDelay = 2 * time.Minute // let start-up settle first
	purgeBatchSize    = 5000
	purgeTimeout      = 10 * time.Minute

	// Bounds of audit.retention_days, re-applied defensively.
	minRetentionDays = 30
	maxRetentionDays = 3650
)

// retentionDays returns the configured retention, clamped to its bounds.
func retentionDays(configured int64) int64 {
	switch {
	case configured < minRetentionDays:
		return minRetentionDays
	case configured > maxRetentionDays:
		return maxRetentionDays
	}
	return configured
}

// runPurge purges once shortly after start-up, then daily, until ctx ends.
func (m *Module) runPurge(ctx context.Context) {
	timer := time.NewTimer(purgeInitialDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if _, err := m.purge(ctx); err != nil && ctx.Err() == nil {
				m.log.WarnContext(ctx, "auditlog: retention purge failed", "err", err)
			}
			timer.Reset(purgeInterval)
		}
	}
}

// purge deletes entries older than the retention period in batches and
// records the purge itself in the audit log.
func (m *Module) purge(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, purgeTimeout)
	defer cancel()
	days := retentionDays(m.settings.Int(settings.AuditRetentionDays))
	cutoff := m.now().Add(-time.Duration(days) * 24 * time.Hour)
	var total int64
	for {
		n, err := m.repo.purgeBatch(ctx, cutoff, purgeBatchSize)
		total += n
		if err != nil {
			return total, err
		}
		if n < purgeBatchSize {
			break
		}
	}
	if total > 0 {
		m.log.InfoContext(ctx, "auditlog: purged old entries", "count", total, "retention_days", days)
		m.audit.Log(ctx, audit.Entry{
			Action:   "audit.purge",
			Actor:    audit.System,
			Metadata: map[string]any{"deleted": total, "retention_days": days, "cutoff": cutoff.UTC()},
		})
	}
	return total, nil
}
