// Package runner is the agent's service loop ("infradash-agent run"): it
// reports live metrics every report interval, schedules inventories (startup,
// interval, change detection every 60 s, server request, retry after a failed
// send), applies the server-pushed AgentConfig, and handles failures
// (exponential backoff with jitter, 401 → slow retry, 413 → resend without
// inventory, 429 → Retry-After) until its context is cancelled (SIGTERM).
package runner

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/collector"
	"github.com/M4xyll/InfraDash/internal/agent/state"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// Timing defaults.
const (
	defaultPrimeDelay    = time.Second      // CPU/network baseline before the first report
	defaultStartupWait   = 20 * time.Second // max wait for the startup inventory
	slowRetryInterval    = 5 * time.Minute  // after 401 / 426 (agent-protocol.md §1)
	minCycleDelay        = time.Second      // floor between two reports
	maxCycleCollectDelay = 30 * time.Second // bound on one live collection
)

// Collector is the part of collector.Collector the runner uses.
type Collector interface {
	Prime(ctx context.Context, t collector.Toggles)
	Live(ctx context.Context, t collector.Toggles) *collector.LiveSample
	Inventory(ctx context.Context, t collector.Toggles) *collector.InventorySample
	RunSmartTests(ctx context.Context, tests []protocol.SmartTestRequest)
}

// Transport sends reports (transport.Client).
type Transport interface {
	Report(ctx context.Context, r *protocol.Report) (*protocol.ReportResponse, error)
}

// Credentials are reloaded from the config file after a 401, in case the
// host was re-enrolled while the agent was running.
type Credentials struct {
	Transport Transport
	AgentID   string
	ServerURL string
}

// Options configures a Runner.
type Options struct {
	Collector Collector
	Transport Transport
	// Reload re-reads the configuration after a 401. It returns nil when the
	// credentials did not change. Optional.
	Reload    func(ctx context.Context) (*Credentials, error)
	Logger    *slog.Logger
	Clock     Clock          // defaults to the wall clock
	Rand      func() float64 // jitter source in [0,1); defaults to math/rand
	Version   string         // agent version sent in reports
	AgentID   string
	ServerURL string
	StatePath string // "" disables state.json
	// InitialConfig is the last server config (from state.json), applied
	// until the first report response.
	InitialConfig *protocol.AgentConfig
	PrimeDelay    time.Duration // default 1 s
	StartupWait   time.Duration // default 20 s
	// Updater optionally checks for a newer agent build after successful
	// reports (agent self-update). It keeps its own schedule; when it returns
	// update.ErrRestart the loop stops and Run returns that error.
	Updater Updater
}

// Runner is the report loop. Run must be called once.
type Runner struct {
	collector Collector
	transport Transport
	reload    func(ctx context.Context) (*Credentials, error)
	log       *slog.Logger
	clock     Clock
	version   string

	primeDelay, startupWait time.Duration

	cfg          protocol.AgentConfig
	sched        *schedule
	backoff      *backoff
	status       *statusRecorder
	unauthorized bool
	unsupported  bool

	invRunning bool
	invResults chan inventoryResult // capacity 1: one collection in flight at most
	pending    *inventoryResult     // collected, waiting to be sent

	updater    Updater // nil disables self-update
	restartErr error   // set when the updater applied a new build
}

// Updater checks for and applies agent self-updates (update.Agent).
type Updater interface {
	MaybeUpdate(ctx context.Context) error
}

// New validates options and builds a Runner.
func New(o Options) (*Runner, error) {
	if o.Collector == nil || o.Transport == nil {
		return nil, errors.New("runner: collector and transport are required")
	}
	r := &Runner{
		collector: o.Collector, transport: o.Transport, reload: o.Reload,
		log: o.Logger, clock: o.Clock, version: o.Version,
		primeDelay: o.PrimeDelay, startupWait: o.StartupWait,
		invResults: make(chan inventoryResult, 1),
		updater:    o.Updater,
	}
	if r.log == nil {
		r.log = slog.New(slog.DiscardHandler)
	}
	if r.clock == nil {
		r.clock = realClock{}
	}
	rnd := o.Rand
	if rnd == nil {
		rnd = rand.Float64
	}
	if r.primeDelay <= 0 {
		r.primeDelay = defaultPrimeDelay
	}
	if r.startupWait <= 0 {
		r.startupWait = defaultStartupWait
	}
	r.cfg = normalizeConfig(protocol.DefaultConfig)
	if o.InitialConfig != nil && !isEmptyConfig(*o.InitialConfig) {
		r.cfg = normalizeConfig(*o.InitialConfig)
	}
	r.sched = newSchedule(inventoryInterval(r.cfg))
	r.backoff = newBackoff(rnd)
	r.status = newStatusRecorder(o.StatePath, r.log, state.State{
		AgentID: o.AgentID, ServerURL: o.ServerURL, Version: o.Version, StartedAt: r.clock.Now().UTC(),
	})
	return r, nil
}

// Run reports until ctx is cancelled, then flushes the state and returns nil.
func (r *Runner) Run(ctx context.Context) error {
	r.log.Info("agent started", "version", r.version,
		"report_interval_s", r.cfg.ReportIntervalSeconds, "inventory_interval_s", r.cfg.InventoryIntervalSeconds)
	r.collector.Prime(ctx, toggles(r.cfg))
	r.startInventory(ctx, r.clock.Now())
	r.awaitStartup(ctx)

	var delay time.Duration
	for {
		if delay > 0 {
			select {
			case <-ctx.Done():
				return r.shutdown()
			case <-r.clock.After(delay):
			}
		}
		if ctx.Err() != nil {
			return r.shutdown()
		}
		delay = r.cycle(ctx)
		if r.restartErr != nil {
			// A new build was swapped in: exit so the service manager
			// restarts the agent into it. The state is flushed first.
			_ = r.shutdown()
			return r.restartErr
		}
	}
}

// awaitStartup waits for the startup inventory (bounded) and at least the
// prime delay, so the first report carries the inventory and real rates.
func (r *Runner) awaitStartup(ctx context.Context) {
	primed := r.clock.After(r.primeDelay)
	timeout := r.clock.After(r.startupWait)
	haveInventory, havePrime := false, false
	for !haveInventory || !havePrime {
		select {
		case res := <-r.invResults:
			r.onInventory(res)
			haveInventory = true
		case <-primed:
			havePrime = true
		case <-timeout:
			if !haveInventory {
				r.log.Warn("startup inventory is slow; reporting metrics first, it will follow")
			}
			return
		case <-ctx.Done():
			return
		}
	}
}

// shutdown persists the state on SIGTERM.
func (r *Runner) shutdown() error {
	r.status.flush(r.clock.Now())
	r.log.Info("agent stopped")
	return nil
}
