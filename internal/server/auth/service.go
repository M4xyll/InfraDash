package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/ratelimit"
	"github.com/infradash/infradash/internal/server/secrets"
	"github.com/infradash/infradash/internal/server/settings"
)

// Per-IP (or per-user for "sensitive") request budgets.
const (
	loginPerMinute     = 10
	setupPerMinute     = 5
	verifyPerMinute    = 5
	sensitivePerMinute = 10 // password-checking endpoints of a signed-in user
)

// Service is the authentication service: middlewares, session management and
// the auth HTTP module.
type Service struct {
	cfg       *config.Config
	log       *slog.Logger
	pool      *pgxpool.Pool // nil in unit tests
	repo      *repository   // nil in unit tests
	creds     credentialStore
	settings  settingsStore
	audit     auditLogger
	box       *secrets.Box
	passwords *passwordHasher
	replay    *replayGuard
	mfaFails  *attemptCounter
	limits    limiters
	now       func() time.Time

	setupMu    sync.Mutex
	setupToken string
	setupDone  atomic.Bool
}

type limiters struct {
	login, setup, verify, sensitive *ratelimit.Limiter
}

// serviceDeps lets tests assemble a Service from fakes.
type serviceDeps struct {
	cfg       *config.Config
	log       *slog.Logger
	pool      *pgxpool.Pool
	repo      *repository
	creds     credentialStore
	settings  settingsStore
	audit     auditLogger
	box       *secrets.Box
	passwords *passwordHasher
	now       func() time.Time
}

// New builds the authentication service from the shared dependencies.
func New(d *core.Deps) (*Service, error) {
	if d == nil || d.DB == nil || d.Config == nil || d.Secrets == nil || d.Settings == nil || d.Audit == nil {
		return nil, errors.New("auth: missing dependencies (DB, Config, Secrets, Settings and Audit are required)")
	}
	repo := &repository{db: d.DB}
	return newService(serviceDeps{
		cfg:       d.Config,
		log:       d.Log,
		pool:      d.DB,
		repo:      repo,
		creds:     repo,
		settings:  d.Settings,
		audit:     d.Audit,
		box:       d.Secrets,
		passwords: newPasswordHasher(defaultArgonParams, maxConcurrentHashes),
	}), nil
}

func newService(d serviceDeps) *Service {
	if d.log == nil {
		d.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if d.now == nil {
		d.now = time.Now
	}
	if d.passwords == nil {
		d.passwords = newPasswordHasher(defaultArgonParams, maxConcurrentHashes)
	}
	return &Service{
		cfg:       d.cfg,
		log:       d.log,
		pool:      d.pool,
		repo:      d.repo,
		creds:     d.creds,
		settings:  d.settings,
		audit:     d.audit,
		box:       d.box,
		passwords: d.passwords,
		replay:    newReplayGuard(),
		mfaFails:  newAttemptCounter(pendingSessionTTL),
		limits: limiters{
			login:     ratelimit.PerMinute(loginPerMinute),
			setup:     ratelimit.PerMinute(setupPerMinute),
			verify:    ratelimit.PerMinute(verifyPerMinute),
			sensitive: ratelimit.PerMinute(sensitivePerMinute),
		},
		now: d.now,
	}
}

// NeedsSetup reports whether no user exists yet. Once a user exists the
// answer is cached: the last-admin guards prevent going back to zero users.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	if s.setupDone.Load() {
		return false, nil
	}
	exists, err := anyUserExists(ctx, s.pool)
	if err != nil {
		return false, err
	}
	if exists {
		s.setupDone.Store(true)
	}
	return !exists, nil
}

// SetSetupToken installs the one-time token required by POST /api/v1/setup.
// An empty token disables setup.
func (s *Service) SetSetupToken(token string) {
	s.setupMu.Lock()
	s.setupToken = token
	s.setupMu.Unlock()
}

// checkSetupToken compares candidate with the setup token in constant time.
func (s *Service) checkSetupToken(candidate string) bool {
	s.setupMu.Lock()
	token := s.setupToken
	s.setupMu.Unlock()
	return token != "" && secrets.EqualString(candidate, token)
}

// HashPassword hashes a password with the current argon2id parameters. Callers
// must validate it with CheckPasswordPolicy first.
func (s *Service) HashPassword(ctx context.Context, password string) (string, error) {
	return s.passwords.Hash(ctx, password)
}

// RevokeUserSessions deletes every session of userID except exceptSessionID
// ("" revokes all). Used on password change/reset and account deactivation.
func (s *Service) RevokeUserSessions(ctx context.Context, userID, exceptSessionID string) (int64, error) {
	n, err := s.repo.deleteUserSessions(ctx, userID, exceptSessionID)
	if err == nil {
		s.replay.Forget(userID)
	}
	return n, err
}

// idleTimeout is the inactivity period after which a session expires.
func (s *Service) idleTimeout() time.Duration {
	m := s.settings.Int(settings.SessionIdleMinutes)
	if m <= 0 {
		m = 720
	}
	return time.Duration(m) * time.Minute
}

// maxSessionAge is the absolute lifetime of a session.
func (s *Service) maxSessionAge() time.Duration {
	h := s.settings.Int(settings.SessionMaxHours)
	if h <= 0 {
		h = 168
	}
	return time.Duration(h) * time.Hour
}

// require2FA reports whether 2FA is mandatory for session users.
func (s *Service) require2FA() bool { return s.settings.Bool(settings.Require2FA) }
