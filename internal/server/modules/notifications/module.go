// Package notifications implements notification channels (docs/api.md §7:
// webhook, Discord, Slack, Telegram) and the dispatcher that turns bus
// events into notifications.
//
// Pipeline: bus event → translate (Message) → enabled channels subscribed to
// the event (cached) → flap damping per (channel, subject, event), at most one
// per 60 s → burst aggregation (> 10 messages within 10 s for a channel are
// folded into one summary) → bounded queues (1000) → 4 workers → per-type
// formatting → safe HTTP client (3 attempts, exponential backoff, 429
// Retry-After ≤ 60 s, 10 s timeout, link-local/metadata destinations blocked,
// responses capped at 64 KiB) → last_sent_at / last_error.
//
// Secrets (URLs with tokens, bot tokens, signing secrets) are encrypted at
// rest with an AAD bound to the channel id and never returned nor logged.
package notifications

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/ratelimit"
	"github.com/infradash/infradash/internal/server/secrets"
	"github.com/infradash/infradash/internal/server/settings"
)

// testsPerMinute limits POST .../test per channel (each one calls a third party).
const testsPerMinute = 10

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// settingsReader is the subset of *settings.Store used by this module.
type settingsReader interface {
	String(key string) string
}

// Module is the notifications module.
type Module struct {
	pool      *pgxpool.Pool
	box       *secrets.Box
	audit     auditLogger
	bus       *events.Bus
	settings  settingsReader
	publicURL string // INFRADASH_PUBLIC_URL fallback
	log       *slog.Logger
	now       func() time.Time

	cache       *channelCache
	sender      *sender
	testLimiter *ratelimit.Limiter
	started     atomic.Bool
}

var (
	_ core.Module  = (*Module)(nil)
	_ core.Starter = (*Module)(nil)
)

// New creates the notifications module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Secrets == nil || d.Bus == nil || d.Settings == nil {
		return nil, errors.New("notifications: missing dependencies (DB, Audit, Secrets, Bus and Settings are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	version, publicURL := "", ""
	if d.Config != nil {
		version, publicURL = d.Config.Version, d.Config.PublicURL
	}
	m := &Module{
		pool:        d.DB,
		box:         d.Secrets,
		audit:       d.Audit,
		bus:         d.Bus,
		settings:    d.Settings,
		publicURL:   publicURL,
		log:         log,
		now:         time.Now,
		sender:      newSender(version),
		testLimiter: ratelimit.PerMinute(testsPerMinute),
	}
	m.cache = newChannelCache(m.loadEnabledChannels, func() time.Time { return m.now() })
	return m, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "notifications" }

// Start implements core.Starter: it subscribes to the bus and launches the
// dispatcher, which stops when ctx is cancelled.
func (m *Module) Start(ctx context.Context) error {
	if !m.started.CompareAndSwap(false, true) {
		return errors.New("notifications: already started")
	}
	sub := m.bus.Subscribe("notifications", busBuffer, busEvents...)
	d := newDispatcher(m.log, func() time.Time { return m.now() })
	d.channels = m.cache.enabled
	d.translate = func(ctx context.Context, ev events.Event) (*Message, bool) {
		return translate(ctx, ev, func(ctx context.Context, id string) (string, string, error) {
			return lookupAsset(ctx, m.pool, id)
		})
	}
	d.deliver = m.deliverJob
	d.start(ctx, sub.C, sub.Close)
	go m.testLimiter.Run(ctx, 10*time.Minute)
	return nil
}

// instance returns the name and public URL used in messages. Links are only
// added when a public URL is configured (setting, then environment).
func (m *Module) instance() instanceInfo {
	name := orFallback(m.settings.String(settings.InstanceName), "InfraDash")
	u := strings.TrimRight(m.settings.String(settings.InstancePublicURL), "/")
	if u == "" {
		u = strings.TrimRight(m.publicURL, "/")
	}
	if u != "" && !httpx.IsHTTPURL(u) {
		u = ""
	}
	return instanceInfo{Name: name, URL: u}
}
