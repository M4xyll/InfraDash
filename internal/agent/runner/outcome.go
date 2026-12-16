package runner

import (
	"context"
	"errors"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/transport"
	"github.com/M4xyll/InfraDash/internal/agent/update"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// handleOutcome updates the loop state after a report attempt and returns
// the delay before the next attempt.
func (r *Runner) handleOutcome(ctx context.Context, start time.Time, inv *inventoryResult, resp *protocol.ReportResponse, err error) time.Duration {
	now := r.clock.Now()
	if err == nil {
		return r.onSuccess(ctx, start, now, inv, resp)
	}
	if ctx.Err() != nil {
		return 0 // shutting down: the loop exits on its next check
	}
	r.status.report(now, err, false, nil)

	var rateLimited *transport.RateLimitedError
	switch {
	case errors.Is(err, transport.ErrUnauthorized):
		if !r.unauthorized {
			r.log.Error("THE SERVER REJECTED THE AGENT TOKEN: the agent was revoked or deleted. "+
				"Reporting is suspended; retrying every 5 minutes. Re-enroll this host with "+
				"\"infradash-agent enroll --server URL --force\" (or re-run the installer with --reenroll).",
				"err", err)
		} else {
			r.log.Warn("agent token still rejected by the server", "retry_in", slowRetryInterval)
		}
		r.unauthorized = true
		return slowRetryInterval

	case errors.Is(err, transport.ErrUnsupportedProtocol):
		if !r.unsupported {
			r.log.Error("the server does not support this agent's protocol version: upgrade the agent (or the server)",
				"agent_version", r.version, "protocol_version", protocol.Version, "err", err)
		}
		r.unsupported = true
		return slowRetryInterval

	case errors.As(err, &rateLimited):
		delay := rateLimited.RetryAfter
		if delay <= 0 {
			delay = r.backoff.Next()
		}
		delay = max(delay, reportInterval(r.cfg))
		r.log.Warn("rate limited by the server", "retry_in", delay)
		return delay

	default:
		delay := r.backoff.Next()
		attrs := []any{"err", err, "retry_in", delay.Round(100 * time.Millisecond), "consecutive_failures", r.backoff.Failures()}
		if inv != nil {
			attrs = append(attrs, "inventory", "kept for the next attempt")
		}
		r.log.Warn("report failed", attrs...)
		return delay
	}
}

// onSuccess applies a successful answer.
func (r *Runner) onSuccess(ctx context.Context, start, now time.Time, inv *inventoryResult, resp *protocol.ReportResponse) time.Duration {
	if r.backoff.Failures() > 0 {
		r.log.Info("report delivered again", "after_failures", r.backoff.Failures())
	}
	r.backoff.Reset()
	if r.unauthorized {
		r.log.Info("the server accepts the agent token again: reporting resumed")
		r.unauthorized = false
		r.sched.force(reasonReauthorize)
	}
	if r.unsupported {
		r.log.Info("the server accepts this agent's protocol version again")
		r.unsupported = false
	}
	if inv != nil {
		r.sched.sent(inv.sample.Hash, now)
		r.pending = nil
		r.log.Debug("inventory delivered", "reason", string(inv.reason))
	}
	var cfg *protocol.AgentConfig
	if resp != nil {
		r.applyConfig(resp.Config)
		cfg = &r.cfg
		if resp.RequestInventory {
			r.sched.force(reasonRequested)
		}
		if len(resp.SmartTests) > 0 {
			r.startSmartTests(resp.SmartTests)
		}
	}
	r.status.report(now, nil, inv != nil, cfg)
	if r.updater != nil && r.restartErr == nil {
		if err := r.updater.MaybeUpdate(ctx); err != nil {
			if errors.Is(err, update.ErrRestart) {
				r.restartErr = err
				return 0 // the Run loop exits on its next check
			}
			r.log.Warn("self-update failed; keeping the running build", "err", err)
		}
	}
	return r.nextDelay(start)
}

// startSmartTests launches the requested SMART self-tests in the background:
// starting one can take tens of seconds per disk and must not delay the next
// report cycle.
func (r *Runner) startSmartTests(tests []protocol.SmartTestRequest) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		r.collector.RunSmartTests(ctx, tests)
	}()
}

// applyConfig adopts the server-pushed AgentConfig immediately.
func (r *Runner) applyConfig(c protocol.AgentConfig) {
	if isEmptyConfig(c) {
		return
	}
	c = normalizeConfig(c)
	if c == r.cfg {
		return
	}
	old := r.cfg
	r.cfg = c
	r.sched.interval = inventoryInterval(c)
	if toggles(old) != toggles(c) {
		r.sched.force(reasonToggles)
	}
	r.log.Info("server configuration applied",
		"report_interval_s", c.ReportIntervalSeconds, "inventory_interval_s", c.InventoryIntervalSeconds,
		"collect_docker", c.CollectDocker, "collect_proxmox", c.CollectProxmox)
}
