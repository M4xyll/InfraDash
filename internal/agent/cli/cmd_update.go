package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/config"
	"github.com/M4xyll/InfraDash/internal/agent/update"
	"github.com/M4xyll/InfraDash/internal/agent/version"
)

// cmdUpdate implements "infradash-agent update [--check]": ask the server
// which agent build it distributes, compare with the running one and, without
// --check, download, verify and swap the binary in place. The service must be
// restarted afterwards (systemd does it automatically after an automated
// update).
func cmdUpdate(ctx context.Context, args []string, env Env) int {
	fs := newFlagSet("update", "[--config PATH] [--check]", env.Stderr)
	path := fs.String("config", config.DefaultPath, "agent configuration file")
	checkOnly := fs.Bool("check", false, "only report whether a newer build exists")
	if code := parseFlags(fs, args, env.Stderr); code >= 0 {
		return code
	}
	cfg, warnings, err := config.Load(*path)
	if err != nil {
		fmt.Fprintf(env.Stderr, "infradash-agent: %v\n", err)
		return ExitUsage
	}
	for _, w := range warnings {
		fmt.Fprintf(env.Stderr, "infradash-agent: warning: %v\n", w)
	}
	if err := cfg.ValidateEnrolled(); err != nil {
		fmt.Fprintf(env.Stderr, "infradash-agent: %v\n", err)
		return ExitUsage
	}
	info := version.New(env.Version)
	tr, err := newTransport(cfg, info)
	if err != nil {
		fmt.Fprintf(env.Stderr, "infradash-agent: %v\n", err)
		return ExitUsage
	}
	interval := time.Duration(cfg.Update.CheckIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = update.DefaultCheckInterval
	}
	ua := update.New(update.Options{Client: tr, Current: info.Version, CheckInterval: interval})

	// Force one check regardless of the configured interval.
	if err := ua.Check(ctx); err != nil {
		fmt.Fprintf(env.Stderr, "infradash-agent: %v\n", err)
		return ExitFailure
	}
	avail, candidate := ua.Available()
	if !avail {
		fmt.Fprintln(env.Stdout, "up to date ("+info.Version+")")
		return ExitOK
	}
	fmt.Fprintf(env.Stdout, "update available: %s -> %s\n", info.Version, candidate)
	if *checkOnly {
		return ExitOK
	}
	if err := ua.Apply(ctx); err != nil {
		fmt.Fprintf(env.Stderr, "infradash-agent: %v\n", err)
		return ExitFailure
	}
	fmt.Fprintln(env.Stdout, "binary replaced; restart the service to run the new build:")
	fmt.Fprintln(env.Stdout, "  systemctl restart infradash-agent")
	return ExitOK
}
