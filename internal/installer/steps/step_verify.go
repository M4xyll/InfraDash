package steps

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Verification timing (agent-protocol.md §8: up to 30 s).
const (
	VerifyTimeout   = 30 * time.Second
	verifyInterval  = time.Second
	crashCheckAfter = 3 * time.Second
)

func verifyStep() Step {
	return Step{
		ID:     StepVerify,
		Title:  "Verify first report",
		Weight: 3,
		Describe: func(*Context) string {
			return "Wait up to 30 s for the agent's first successful report to the server"
		},
		Run: runVerify,
	}
}

// reportedSince reports whether st proves a successful report made by the
// process started at start (timestamps may be truncated to the second).
func reportedSince(st AgentStatus, start time.Time) bool {
	if !st.LastSuccess || st.LastReportAt == nil {
		return false
	}
	return !st.LastReportAt.Before(start.Truncate(time.Second))
}

func runVerify(ctx context.Context, c *Context) error {
	agent := c.agent()
	begin := c.Sys.Clock.Now()
	var last AgentStatus
	var lastErr error
	inactive := 0
	for {
		elapsed := c.Sys.Clock.Now().Sub(begin)
		st, err := agent.status(ctx)
		if err == nil {
			last, lastErr = st, nil
			if reportedSince(st, c.ServiceStart) {
				c.Status = st
				c.Note("first report after %s", c.Sys.Clock.Now().Sub(c.ServiceStart).Round(100*time.Millisecond))
				return nil
			}
		} else {
			lastErr = err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// A crash-looping service shows up as not active (systemd is waiting
		// for RestartSec): fail fast instead of waiting the full timeout.
		if elapsed >= crashCheckAfter {
			if serviceActive(ctx, c) {
				inactive = 0
			} else if inactive++; inactive >= 2 {
				return verifyFailure(ctx, c, last, lastErr)
			}
		}
		msg := "Waiting for the first report…"
		if last.LastError != "" {
			msg = "Retrying: " + last.LastError
		}
		c.Progress(min(elapsed.Seconds()/VerifyTimeout.Seconds(), 0.99), msg)
		if elapsed >= VerifyTimeout {
			break
		}
		if err := c.sleep(ctx, verifyInterval); err != nil {
			return err
		}
	}
	return verifyFailure(ctx, c, last, lastErr)
}

func serviceActive(ctx context.Context, c *Context) bool {
	_, err := c.Sys.Runner.Run(ctx, Command{Path: "systemctl", Args: []string{"is-active", "--quiet", UnitName}})
	return err == nil
}

func verifyFailure(ctx context.Context, c *Context, last AgentStatus, lastErr error) error {
	journal := "journalctl -u " + UnitName + " -n 50 --no-pager"
	if !serviceActive(ctx, c) {
		msg := "the agent service is not running"
		if last.LastError != "" {
			msg += " (last error: " + last.LastError + ")"
		}
		return WithHint(errors.New(msg), "Look at the service logs: "+journal)
	}
	if last.LastError != "" {
		return WithHint(fmt.Errorf("the agent could not report: %s", last.LastError),
			"The service is installed and will keep retrying. Check connectivity to the server, then: "+journal)
	}
	if lastErr != nil {
		return WithHint(fmt.Errorf("could not read the agent status: %w", lastErr), "Check: "+journal)
	}
	return WithHint(fmt.Errorf("no report within %s", VerifyTimeout),
		"The service is running and will keep retrying. Check: "+journal)
}
