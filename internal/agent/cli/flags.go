package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/infradash/infradash/internal/agent/config"
)

// newFlagSet returns a flag set that reports errors on stderr.
func newFlagSet(name, synopsis string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: infradash-agent %s %s\n\nFlags:\n", name, synopsis)
		fs.PrintDefaults()
	}
	return fs
}

// parseFlags parses args and maps the outcome to an exit code: -1 means
// "continue".
func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) int {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "infradash-agent %s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		return ExitUsage
	}
	return -1
}

// proxmoxModeFlag parses --proxmox=auto|true|false.
type proxmoxModeFlag struct{ mode config.ProxmoxMode }

// String implements flag.Value.
func (f *proxmoxModeFlag) String() string {
	if f == nil || f.mode == "" {
		return string(config.ProxmoxAuto)
	}
	return string(f.mode)
}

// Set implements flag.Value.
func (f *proxmoxModeFlag) Set(s string) error {
	m, err := config.ParseProxmoxMode(s)
	if err != nil {
		return err
	}
	f.mode = m
	return nil
}
