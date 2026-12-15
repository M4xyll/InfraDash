package steps

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

func preflightStep() Step {
	return Step{
		ID:     StepPreflight,
		Title:  "Pre-flight checks",
		Weight: 1,
		Describe: func(c *Context) string {
			return "Check this host (root, Linux, systemd, " + c.Env.Arch + ") and reach " + c.Options.ServerURL
		},
		Run: runPreflight,
	}
}

func runPreflight(ctx context.Context, c *Context) error {
	if err := enforceLocalChecks(c, LocalChecks(c.Env, c.Options)); err != nil {
		return err
	}
	c.Progress(0.5, "Contacting "+c.Options.ServerURL)
	client, err := newHTTPClient(c.Sys, c.Options)
	if err != nil {
		return err
	}
	c.http = client
	info, err := probeServer(ctx, c.Sys, client, c.Options.ServerURL)
	if err != nil {
		return err
	}
	c.Server = info
	c.Logf("server v%s reachable in %s", info.Version, info.Latency)
	if info.SkewTooLarge() {
		c.Warnf("The local clock differs from the server by %s. Enable NTP (timedatectl set-ntp true).", info.ClockSkew.Abs())
	}
	c.Note("server v%s", strings.TrimPrefix(info.Version, "v"))
	return nil
}

// enforceLocalChecks logs every check and fails on the first blocking one.
func enforceLocalChecks(c *Context, checks []Check) error {
	var failed []Check
	for _, ch := range checks {
		mark := "ok"
		switch ch.Status {
		case CheckFail:
			mark = "FAIL"
			failed = append(failed, ch)
		case CheckWarn:
			mark = "warn"
		case CheckInfo:
			mark = "info"
		}
		c.Logf("[%s] %s: %s", mark, ch.Label, ch.Detail)
	}
	if len(failed) == 0 {
		return nil
	}
	f := failed[0]
	return WithHint(errors.New(f.Label+": "+f.Detail), f.Hint)
}

func uninstallPreflightStep() Step {
	return Step{
		ID:       StepUninstallPreflight,
		Title:    "Pre-flight checks",
		Weight:   1,
		Describe: func(*Context) string { return "Check administrator privileges and systemd" },
		Run: func(_ context.Context, c *Context) error {
			if err := enforceLocalChecks(c, LocalChecks(c.Env, c.Options)); err != nil {
				return err
			}
			if !c.Env.Existing.Any() && c.Options.Mode() == ModeUninstall {
				c.Note("no installation found")
			}
			return nil
		},
	}
}

// requireHTTP returns the client created by preflight (or a new one).
func (c *Context) requireHTTP() error {
	if c.http != nil {
		return nil
	}
	client, err := newHTTPClient(c.Sys, c.Options)
	if err != nil {
		return fmt.Errorf("http client: %w", err)
	}
	c.http = client
	return nil
}
