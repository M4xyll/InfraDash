package auth

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/ratelimit"
)

// limiterIdleEviction forgets rate-limit buckets unused for this long.
const limiterIdleEviction = 15 * time.Minute

// module exposes the auth endpoints and background jobs of a Service.
type module struct {
	svc *Service
}

var (
	_ core.Module          = (*module)(nil)
	_ core.PublicAPIRoutes = (*module)(nil)
	_ core.Starter         = (*module)(nil)
)

// Module returns the auth HTTP module. The value also implements
// core.PublicAPIRoutes (setup, login, 2FA verification, logout) and
// core.Starter (session cleanup, limiter eviction).
func (s *Service) Module() core.Module { return &module{svc: s} }

// Name implements core.Module.
func (m *module) Name() string { return "auth" }

// Start implements core.Starter.
func (m *module) Start(ctx context.Context) error {
	s := m.svc
	for _, l := range []*ratelimit.Limiter{s.limits.login, s.limits.setup, s.limits.verify, s.limits.sensitive} {
		go l.Run(ctx, limiterIdleEviction)
	}
	go s.runMaintenance(ctx)
	return nil
}
