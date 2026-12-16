package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/collector"
	"github.com/M4xyll/InfraDash/internal/agent/config"
	"github.com/M4xyll/InfraDash/internal/agent/runner"
	"github.com/M4xyll/InfraDash/internal/agent/state"
	"github.com/M4xyll/InfraDash/internal/agent/transport"
	"github.com/M4xyll/InfraDash/internal/agent/update"
	"github.com/M4xyll/InfraDash/internal/agent/version"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// cmdRun implements "infradash-agent run": the foreground service loop.
func cmdRun(ctx context.Context, args []string, env Env) int {
	fs := newFlagSet("run", "[--config PATH]", env.Stderr)
	path := fs.String("config", config.DefaultPath, "agent configuration file")
	if code := parseFlags(fs, args, env.Stderr); code >= 0 {
		return code
	}
	cfg, warnings, err := config.Load(*path)
	if err != nil {
		fmt.Fprintf(env.Stderr, "infradash-agent: %v\n", err)
		return ExitUsage
	}
	log := newLogger(env.Stderr, cfg.SlogLevel())
	for _, w := range warnings {
		log.Warn("unsafe configuration file permissions", "detail", w)
	}
	if err := cfg.ValidateEnrolled(); err != nil {
		log.Error("invalid configuration", "path", *path, "err", err)
		return ExitUsage
	}

	info := version.New(env.Version)
	tr, err := newTransport(cfg, info)
	if err != nil {
		log.Error("invalid server settings", "err", err)
		return ExitUsage
	}
	col, err := collector.New(collector.Options{Config: cfg, UserAgent: info.UserAgent(), Logger: log})
	if err != nil {
		log.Error("cannot initialise the collectors", "err", err)
		return ExitUsage
	}
	defer col.Close()

	var initial *protocol.AgentConfig
	if st, err := state.Load(cfg.StateFile); err != nil {
		log.Warn("ignoring the state file", "path", cfg.StateFile, "err", err)
	} else if st != nil && st.AgentID == cfg.AgentID {
		initial = st.ServerConfig
	}

	r, err := runner.New(runner.Options{
		Collector: col, Transport: tr, Reload: newReloader(*path, cfg, info, log), Logger: log,
		Version: info.Version, AgentID: cfg.AgentID, ServerURL: cfg.ServerURL,
		StatePath: cfg.StateFile, InitialConfig: initial, Updater: newUpdater(cfg, tr, info, log),
	})
	if err != nil {
		log.Error("cannot start", "err", err)
		return ExitUsage
	}
	log.Info("configuration loaded", "path", *path, "config", cfg)
	if err := r.Run(ctx); err != nil {
		if errors.Is(err, update.ErrRestart) {
			log.Info("a new agent build is in place; restarting into it")
			return restartIntoSelf(env)
		}
		log.Error("agent stopped with an error", "err", err)
		return ExitFailure
	}
	return ExitOK
}

// newUpdater builds the self-update manager when the configuration enables it.
func newUpdater(cfg *config.Config, tr *transport.Client, info version.Info, log *slog.Logger) update.Updater {
	if !cfg.Update.Enabled {
		return nil
	}
	interval := time.Duration(cfg.Update.CheckIntervalSeconds) * time.Second
	if cfg.Update.CheckIntervalSeconds == 0 {
		interval = update.DefaultCheckInterval
	}
	return update.New(update.Options{Client: tr, Current: info.Version, CheckInterval: interval, Logger: log})
}

// restartIntoSelf replaces the current process with the (just replaced)
// binary; when the platform cannot exec, exit with EX_TEMPFAIL (75) so
// systemd's Restart=always brings the new build up.
func restartIntoSelf(env Env) int {
	if runtime.GOOS == "windows" {
		return 75
	}
	self, err := os.Executable()
	if err != nil {
		return 75
	}
	err = syscall.Exec(self, os.Args, os.Environ())
	if err != nil {
		fmt.Fprintf(env.Stderr, "infradash-agent: restart after update failed: %v\n", err)
		return 75
	}
	return ExitOK // unreachable
}

// newTransport builds the server client from the config.
func newTransport(cfg *config.Config, info version.Info) (*transport.Client, error) {
	return transport.New(transport.Options{
		ServerURL:         cfg.ServerURL,
		AgentToken:        cfg.AgentToken,
		FingerprintSHA256: cfg.TLS.FingerprintSHA256,
		InsecureHTTP:      cfg.TLS.InsecureHTTP,
		UserAgent:         info.UserAgent(),
	})
}

// newReloader returns the runner's 401 hook: it re-reads the config file and
// returns a new transport when the credentials or server settings changed
// (the host was re-enrolled while the service kept running).
func newReloader(path string, current *config.Config, info version.Info, log *slog.Logger) func(context.Context) (*runner.Credentials, error) {
	var mu sync.Mutex
	active := *current
	return func(context.Context) (*runner.Credentials, error) {
		cfg, warnings, err := config.Load(path)
		if err != nil {
			return nil, err
		}
		if err := cfg.ValidateEnrolled(); err != nil {
			return nil, err
		}
		mu.Lock()
		defer mu.Unlock()
		if cfg.AgentToken == active.AgentToken && cfg.ServerURL == active.ServerURL && cfg.TLS == active.TLS {
			return nil, nil
		}
		for _, w := range warnings {
			log.Warn("unsafe configuration file permissions", "detail", w)
		}
		tr, err := newTransport(cfg, info)
		if err != nil {
			return nil, err
		}
		active = *cfg
		return &runner.Credentials{Transport: tr, AgentID: cfg.AgentID, ServerURL: cfg.ServerURL}, nil
	}
}
