// Command infradash-server runs the InfraDash API, web UI and background
// workers. Configuration comes from the environment (docs/architecture.md §8).
//
//	infradash-server               run the server
//	infradash-server --version     print the version
//	infradash-server --healthcheck probe the local /healthz (container HEALTHCHECK)
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"strings"

	"github.com/infradash/infradash/internal/server/app"
	"github.com/infradash/infradash/internal/server/config"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

// Exit codes.
const (
	exitOK     = 0
	exitError  = 1 // runtime failure (database unreachable, port in use...)
	exitConfig = 2 // invalid flags or configuration
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("infradash-server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print the version and exit")
	healthcheck := fs.Bool("healthcheck", false, "probe the local /healthz endpoint and exit 0 when healthy, 1 otherwise")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitConfig
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "infradash-server: unexpected argument %q\n", fs.Arg(0))
		return exitConfig
	}

	switch {
	case *showVersion:
		fmt.Fprintf(stdout, "infradash-server %s (%s, %s/%s)\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return exitOK
	case *healthcheck:
		return runHealthcheck(os.Getenv, stderr)
	}

	cfg, err := config.Load(version)
	if err != nil {
		printConfigError(stderr, err)
		return exitConfig
	}
	log := newLogger(stdout, cfg)
	slog.SetDefault(log)

	if err := app.Run(cfg, log); err != nil {
		log.Error("server stopped with an error", "err", err)
		return exitError
	}
	return exitOK
}

// printConfigError lists every configuration problem at once (config.Load
// joins them) so operators can fix them in one go.
func printConfigError(w io.Writer, err error) {
	fmt.Fprintln(w, "infradash-server: invalid configuration:")
	for _, line := range strings.Split(err.Error(), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			fmt.Fprintf(w, "  - %s\n", line)
		}
	}
	fmt.Fprintln(w, "Every setting is an INFRADASH_* environment variable (or <NAME>_FILE pointing to a file).")
}
