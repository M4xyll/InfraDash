// Package energy implements the energy module (docs/api.md §11): the power
// source of each server (its BMC through Redfish or IPMI, the rack PDU outlets
// feeding it over SNMP, or a fixed estimate), a poller that reads them and
// integrates the readings into hourly energy, the electricity tariffs of each
// location, and the read API: live power, month-to-date cost, end-of-month
// forecast and history.
//
// The panel polls, not the agents: BMC and PDU credentials never leave the
// server (encrypted at rest, AAD-bound to their row), a PDU feeding many
// servers is configured once, and servers without an agent are covered.
//
// The module is optional (package features): switched off, its routes answer
// 404 module_disabled and the poller idles; its data is kept.
package energy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/ratelimit"
	"github.com/M4xyll/InfraDash/internal/server/secrets"
)

// testsPerMinute bounds the test endpoints per user (each one reaches out to
// a BMC or a PDU).
const testsPerMinute = 10

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// publisher is the subset of *events.Bus used by this module.
type publisher interface {
	Publish(eventType string, data any)
}

// settingsReader is the subset of *settings.Store used by this module.
type settingsReader interface {
	Int(key string) int64
	Bool(key string) bool
}

// Module is the energy module (core.Module, core.Starter).
type Module struct {
	pool     *pgxpool.Pool
	box      *secrets.Box
	audit    auditLogger
	bus      publisher
	settings settingsReader
	log      *slog.Logger
	now      func() time.Time

	tests  *ratelimit.Limiter
	reader *reader
	poller *poller
}

var (
	_ core.Module  = (*Module)(nil)
	_ core.Starter = (*Module)(nil)
)

// New creates the energy module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil || d.Secrets == nil || d.Bus == nil || d.Settings == nil {
		return nil, errors.New("energy: missing dependencies (DB, Audit, Secrets, Bus and Settings are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	m := &Module{
		pool: d.DB, box: d.Secrets, audit: d.Audit, bus: d.Bus, settings: d.Settings, log: log,
		now:    time.Now,
		tests:  ratelimit.PerMinute(testsPerMinute),
		reader: newReader(),
	}
	m.poller = newPoller(m)
	return m, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "energy" }

// enabled reports whether the module is switched on.
func (m *Module) enabled() bool { return features.Enabled(m.settings, features.Energy) }

// Start implements core.Starter: it launches the poller, the retention purge
// and the janitor of the test rate limiter; all stop with ctx.
func (m *Module) Start(ctx context.Context) error {
	go m.poller.run(ctx)
	go m.runPurge(ctx)
	go m.tests.Run(ctx, 10*time.Minute)
	return nil
}
