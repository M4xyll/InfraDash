package auth

import (
	"context"
	"time"
)

const (
	sessionCleanupInterval = 10 * time.Minute
	memorySweepInterval    = time.Minute
	cleanupTimeout         = 30 * time.Second
)

// runMaintenance purges expired sessions from the database and expired
// entries from the in-memory guards until ctx is cancelled.
func (s *Service) runMaintenance(ctx context.Context) {
	s.cleanupSessions(ctx)
	cleanup := time.NewTicker(sessionCleanupInterval)
	defer cleanup.Stop()
	sweep := time.NewTicker(memorySweepInterval)
	defer sweep.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-cleanup.C:
			s.cleanupSessions(ctx)
		case <-sweep.C:
			now := s.now()
			s.replay.Sweep(now)
			s.mfaFails.Sweep(now)
		}
	}
}

// cleanupSessions deletes sessions past their absolute or idle expiry.
func (s *Service) cleanupSessions(ctx context.Context) {
	cctx, cancel := context.WithTimeout(ctx, cleanupTimeout)
	defer cancel()
	n, err := s.repo.deleteExpiredSessions(cctx, s.idleTimeout())
	if err != nil {
		if ctx.Err() == nil {
			s.log.WarnContext(ctx, "auth: expired session cleanup failed", "err", err)
		}
		return
	}
	if n > 0 {
		s.log.DebugContext(ctx, "auth: expired sessions purged", "count", n)
	}
}
