package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/infradash/infradash/internal/installer/demo"
	"github.com/infradash/infradash/internal/installer/plain"
	"github.com/infradash/infradash/internal/installer/session"
	"github.com/infradash/infradash/internal/installer/steps"
	"github.com/infradash/infradash/internal/installer/tui"
)

// Exit codes.
const (
	exitOK       = 0
	exitFailed   = 1
	exitUsage    = 2
	exitCanceled = 130
)

// Main runs the installer and returns the process exit code.
func Main(args []string, version string) int {
	flags, err := Parse(args, os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "infradash-installer: %v\nRun with --help for usage.\n", err)
		return exitUsage
	}
	switch {
	case flags.Help:
		fmt.Fprint(os.Stdout, Usage)
		return exitOK
	case flags.Version:
		fmt.Fprintf(os.Stdout, "infradash-installer %s\n", version)
		return exitOK
	}

	// A closed terminal or SSH session (SIGHUP) cancels cleanly: the engine
	// stops between steps and temporary files are removed. SIGINT/SIGTERM are
	// handled by the active UI (Bubble Tea, or runPlain below).
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP)
	defer stop()

	sess, cleanup, err := buildSession(ctx, flags, version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "infradash-installer: %v\n", err)
		return exitFailed
	}
	defer cleanup()

	term := detectTerminal(os.Getenv)
	defer term.close()
	sess.Interactive = term.interactive() && !flags.Options.Yes
	sess.Animations = !flags.NoAnimations

	if usePlain(flags, term) {
		return runPlain(ctx, sess, term)
	}
	var in io.Reader
	if f := term.input(); f != nil && f != os.Stdin {
		in = f
	}
	code, err := tui.Run(ctx, sess, in, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "infradash-installer: %v\n", err)
	}
	return code
}

// buildSession assembles the real or simulated host.
func buildSession(ctx context.Context, f Flags, version string) (*session.Session, func(), error) {
	sess := &session.Session{Options: f.Options, Version: version, Demo: f.Demo}
	cleanup := func() {}
	if f.Demo {
		d, err := demo.New(demo.Config{Speed: 1, FailOnce: f.DemoFail})
		if err != nil {
			return nil, nil, fmt.Errorf("demo: %w", err)
		}
		sess.Options = demo.Options(f.Options)
		sess.System, sess.Paths = d.System, d.Paths
		cleanup = func() { _ = d.Close() }
	} else {
		sess.System, sess.Paths = steps.NewOSSystem(), steps.DefaultPaths()
	}

	dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	sess.Env = steps.Detect(dctx, sess.System, sess.Paths)
	cancel()

	// The log is best effort: without root it cannot be opened, and the
	// pre-flight check reports the real problem (missing privileges).
	if log, err := steps.OpenLogSink(sess.System, sess.Paths.Log); err == nil {
		sess.Log, sess.LogPath = log, sess.Paths.Log
		log.Printf("infradash-installer %s, mode %s, demo=%t", version, f.Options.Mode(), f.Demo)
		prev := cleanup
		cleanup = func() { _ = log.Close(); prev() }
	}
	return sess, cleanup, nil
}

func runPlain(ctx context.Context, sess *session.Session, t terminal) int {
	// Plain mode owns SIGINT/SIGTERM: cancel the engine so it cleans up.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := plain.Config{
		Out:   os.Stdout,
		Color: t.stdoutTTY && !t.noColor && !t.dumb,
		Live:  t.stdoutTTY && !t.dumb,
	}
	if sess.Interactive {
		cfg.In = t.input()
	}
	err := plain.Run(ctx, sess, cfg)
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, plain.ErrAborted), errors.Is(err, steps.ErrCancelled), errors.Is(err, plain.ErrNoInput):
		return exitCanceled
	case len(steps.FieldErrors(err)) > 0:
		return exitUsage
	default:
		return exitFailed
	}
}
