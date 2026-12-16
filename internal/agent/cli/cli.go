// Package cli implements the infradash-agent command line (agent-protocol.md
// §7): run, enroll, configure, check, status and version, using the standard flag
// package. Commands write human output to stdout, logs and errors to stderr,
// and never print secrets.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// Exit codes.
const (
	ExitOK      = 0
	ExitFailure = 1 // the command ran and failed (enrollment refused, check failed…)
	ExitUsage   = 2 // invalid flags or configuration
)

// Env is the process environment of a command (injected for tests).
type Env struct {
	Stdout  io.Writer
	Stderr  io.Writer
	Getenv  func(string) string
	Version string // release version injected at link time
	// IsTerminal reports whether w is an interactive terminal (colors).
	// Defaults to a check on *os.File descriptors.
	IsTerminal func(w io.Writer) bool
}

func (e Env) withDefaults() Env {
	if e.Stdout == nil {
		e.Stdout = os.Stdout
	}
	if e.Stderr == nil {
		e.Stderr = os.Stderr
	}
	if e.Getenv == nil {
		e.Getenv = os.Getenv
	}
	if e.IsTerminal == nil {
		e.IsTerminal = func(w io.Writer) bool {
			f, ok := w.(*os.File)
			return ok && term.IsTerminal(int(f.Fd()))
		}
	}
	return e
}

// useColor follows the NO_COLOR convention and avoids escape codes in pipes,
// logs and dumb terminals.
func (e Env) useColor(w io.Writer) bool {
	return e.Getenv("NO_COLOR") == "" && e.Getenv("TERM") != "dumb" && e.IsTerminal(w)
}

const usage = `infradash-agent: InfraDash monitoring agent

Usage:
  infradash-agent run     [--config PATH]           run the reporting service (foreground)
  infradash-agent enroll  --server URL [flags]      enroll this host with an InfraDash server
  infradash-agent configure [--config PATH] [flags] change the Docker/Proxmox settings (root; used by installers)
  infradash-agent check   [--config PATH]           validate the config, collect once, test connectivity
  infradash-agent status  [--config PATH] [--json]  show the enrollment and the last report
  infradash-agent update  [--config PATH] [--check] check for and apply a self-update
  infradash-agent version [--json]                  print version information

Run "infradash-agent <command> --help" for the flags of a command.
`

// Main runs the command named by args[0] and returns the exit code. ctx is
// cancelled on SIGINT/SIGTERM by the caller.
func Main(ctx context.Context, args []string, env Env) int {
	env = env.withDefaults()
	if len(args) == 0 {
		fmt.Fprint(env.Stderr, usage)
		return ExitUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "run":
		return cmdRun(ctx, rest, env)
	case "enroll":
		return cmdEnroll(ctx, rest, env)
	case "configure":
		return cmdConfigure(rest, env)
	case "check":
		return cmdCheck(ctx, rest, env)
	case "status":
		return cmdStatus(rest, env)
	case "update":
		return cmdUpdate(ctx, rest, env)
	case "version", "--version", "-v":
		return cmdVersion(rest, env)
	case "help", "--help", "-h":
		fmt.Fprint(env.Stdout, usage)
		return ExitOK
	default:
		fmt.Fprintf(env.Stderr, "infradash-agent: unknown command %q\n\n%s", strings.TrimSpace(cmd), usage)
		return ExitUsage
	}
}
