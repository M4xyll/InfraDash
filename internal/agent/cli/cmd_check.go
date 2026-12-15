package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/infradash/infradash/internal/agent/collector"
	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/endpoint"
	"github.com/infradash/infradash/internal/agent/transport"
	"github.com/infradash/infradash/internal/agent/version"
	"github.com/infradash/infradash/pkg/protocol"
)

// Check timings.
const (
	checkSampleDelay   = time.Second // between the baseline and the measured sample
	checkCollectBudget = 2 * time.Minute
	checkServerTimeout = 10 * time.Second
)

// cmdCheck implements "infradash-agent check": validate the configuration,
// collect once and print a readable summary, then test connectivity with
// GET /api/agent/v1/version. Exits 1 when anything failed.
func cmdCheck(ctx context.Context, args []string, env Env) int {
	fs := newFlagSet("check", "[--config PATH]", env.Stderr)
	path := fs.String("config", config.DefaultPath, "agent configuration file")
	if code := parseFlags(fs, args, env.Stderr); code >= 0 {
		return code
	}
	info := version.New(env.Version)
	p := printer{w: env.Stdout, color: env.useColor(env.Stdout)}
	fmt.Fprintf(env.Stdout, "%s\n", p.style(ansiBold, info.String()))

	failures := 0
	cfg, valid := checkConfig(p, *path, &failures)

	colCfg := cfg
	if colCfg == nil {
		colCfg = config.Default()
	}
	// Collector problems are already printed in the report: only log them
	// on stderr when debugging.
	logLevel := slog.LevelError
	if colCfg.SlogLevel() == slog.LevelDebug {
		logLevel = slog.LevelDebug
	}
	col, err := collector.New(collector.Options{Config: colCfg, UserAgent: info.UserAgent(), Logger: newLogger(env.Stderr, logLevel)})
	if err != nil {
		p.heading("Collectors")
		p.fail("cannot initialise the collectors: %v", err)
		failures++
	} else {
		defer col.Close()
		failures += checkCollect(ctx, p, col)
	}

	p.heading("Server connectivity")
	if cfg == nil {
		p.skip("skipped: no configuration")
	} else if client, err := newCheckClient(cfg, info); err != nil {
		if valid {
			p.fail("%v", err)
			failures++
		} else {
			p.skip("skipped: fix the server settings above first") // already counted
		}
	} else if !checkServer(ctx, p, client) {
		failures++
	}

	fmt.Fprintln(env.Stdout)
	if failures > 0 {
		fmt.Fprintf(env.Stdout, "%s\n", p.style(ansiRed+ansiBold, fmt.Sprintf("✖ %d problem(s) found", failures)))
		return ExitFailure
	}
	fmt.Fprintf(env.Stdout, "%s\n", p.style(ansiGreen+ansiBold, "✔ all checks passed"))
	return ExitOK
}

// checkConfig loads and validates the config file. It returns the parsed
// config (nil if unreadable) and whether it is fully valid.
func checkConfig(p printer, path string, failures *int) (*config.Config, bool) {
	p.heading("Configuration")
	cfg, warnings, err := config.Load(path)
	if err != nil {
		p.fail("%v", err)
		*failures++
		return nil, false
	}
	for _, w := range warnings {
		p.warn("%s", w)
	}
	valid := true
	if err := cfg.Validate(); err != nil {
		p.failLines("", err)
		*failures++
		valid = false
	} else {
		p.ok("%s is valid", path)
	}
	p.field("server", cfg.ServerURL)
	if cfg.Enrolled() {
		p.field("agent id", cfg.AgentID)
	} else {
		p.warn("not enrolled yet (no agent_id / agent_token)")
	}
	pin := "none (system CA verification)"
	if cfg.TLS.FingerprintSHA256 != "" {
		pin = "pinned leaf certificate"
	}
	if cfg.TLS.InsecureHTTP {
		pin = "plain http allowed (insecure_http)"
	}
	p.field("tls", pin)
	return cfg, valid
}

// newCheckClient builds an unauthenticated client for the public version
// endpoint (the agent token is not needed to test connectivity).
func newCheckClient(cfg *config.Config, info version.Info) (*transport.Client, error) {
	return transport.New(transport.Options{
		ServerURL: cfg.ServerURL, FingerprintSHA256: cfg.TLS.FingerprintSHA256, InsecureHTTP: cfg.TLS.InsecureHTTP,
		UserAgent: info.UserAgent(), Timeout: checkServerTimeout,
	})
}

// checkCollect primes the collectors, samples once and prints the result.
// It returns the number of failed collectors.
func checkCollect(ctx context.Context, p printer, col *collector.Collector) int {
	ctx, cancel := context.WithTimeout(ctx, checkCollectBudget)
	defer cancel()
	col.Prime(ctx, collector.AllToggles)
	select {
	case <-ctx.Done():
	case <-time.After(checkSampleDelay):
	}
	live := col.Live(ctx, collector.AllToggles)
	inv := col.Inventory(ctx, collector.AllToggles)
	printCollected(p, live, inv)
	return countFailures(live.Statuses, inv.Statuses)
}

// checkServer tests GET /api/agent/v1/version (public, no credentials).
func checkServer(ctx context.Context, p printer, client *transport.Client) bool {
	defer client.CloseIdleConnections()
	p.field("endpoint", client.ServerURL()+transport.PathVersion)
	start := time.Now()
	v, err := client.ServerVersion(ctx)
	if err != nil {
		p.fail("server unreachable: %v", err)
		var mismatch *endpoint.FingerprintMismatchError
		if errors.As(err, &mismatch) {
			p.skip("update tls.fingerprint_sha256 only if the server certificate was legitimately renewed")
		}
		return false
	}
	p.ok("server %s answered in %s (protocol %d)", v.Version, time.Since(start).Round(time.Millisecond), v.ProtocolVersion)
	if !v.Compatible() {
		p.fail("the server speaks protocol %d, this agent needs %d: upgrade the server", v.ProtocolVersion, protocol.Version)
		return false
	}
	return true
}
