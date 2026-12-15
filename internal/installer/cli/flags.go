// Package cli parses the installer command line (identical to install.sh),
// assembles a session (real host or --demo simulation) and picks the user
// interface: the premium TUI on capable terminals, plain lines otherwise.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/infradash/infradash/internal/installer/steps"
)

// Flags is the parsed command line.
type Flags struct {
	Options      steps.Options
	Plain        bool
	NoAnimations bool
	Version      bool
	Help         bool
	Demo         bool   // hidden: simulated host, no changes, no root
	DemoFail     string // hidden: INFRADASH_DEMO_FAIL=checksum|enroll|verify
}

// ErrUsage marks command-line errors (exit code 2).
var ErrUsage = errors.New("usage error")

// Parse parses args (without the program name). getenv provides
// INFRADASH_ENROLL_TOKEN so the token can stay out of the process list.
func Parse(args []string, getenv func(string) string) (Flags, error) {
	var f Flags
	var docker, proxmox, token string
	fs := flag.NewFlagSet("infradash-installer", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&token, "token", "", "")
	fs.StringVar(&f.Options.ServerURL, "server", "", "")
	fs.StringVar(&f.Options.Name, "name", "", "")
	fs.StringVar(&docker, "docker", "ask", "")
	fs.StringVar(&proxmox, "proxmox", "auto", "")
	fs.BoolVar(&f.Options.InsecureHTTP, "insecure-http", false, "")
	fs.StringVar(&f.Options.TLSFingerprint, "tls-fingerprint", "", "")
	fs.BoolVar(&f.Options.Uninstall, "uninstall", false, "")
	fs.BoolVar(&f.Options.PurgeProxmoxToken, "purge-proxmox-token", false, "")
	fs.BoolVar(&f.Options.Reenroll, "reenroll", false, "")
	fs.BoolVar(&f.Options.Yes, "yes", false, "")
	fs.BoolVar(&f.Options.Yes, "y", false, "")
	fs.BoolVar(&f.Plain, "plain", false, "")
	fs.BoolVar(&f.NoAnimations, "no-animations", false, "")
	fs.BoolVar(&f.Version, "version", false, "")
	fs.BoolVar(&f.Help, "help", false, "")
	fs.BoolVar(&f.Help, "h", false, "")
	fs.BoolVar(&f.Demo, "demo", false, "")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			f.Help = true
			return f, nil
		}
		return f, fmt.Errorf("%w: %v", ErrUsage, err)
	}
	if fs.NArg() > 0 {
		return f, fmt.Errorf("%w: unexpected argument %q", ErrUsage, fs.Arg(0))
	}
	var err error
	if f.Options.Docker, err = steps.ParseDockerChoice(docker); err != nil {
		return f, fmt.Errorf("%w: %v", ErrUsage, err)
	}
	if f.Options.Proxmox, err = steps.ParseProxmoxChoice(proxmox); err != nil {
		return f, fmt.Errorf("%w: %v", ErrUsage, err)
	}
	if token == "" && getenv != nil {
		token = getenv(steps.EnvEnrollToken)
	}
	f.Options.Token = steps.Secret(strings.TrimSpace(token))
	if f.Demo && getenv != nil {
		f.DemoFail = getenv("INFRADASH_DEMO_FAIL")
	}
	return f, nil
}

// Usage is the help text (the --demo flag is intentionally not listed).
const Usage = `InfraDash agent installer

Usage:
  sudo infradash-installer [--server URL] [options]     asks for the enrollment token
  sudo infradash-installer --uninstall [--purge-proxmox-token]

The enrollment token is read from the prompt or from the INFRADASH_ENROLL_TOKEN
environment variable (as root). --token also works, but other local users can
read it in the process list while the installer runs.

Options:
  --token TOKEN            enrollment token (prefer the prompt or INFRADASH_ENROLL_TOKEN)
  --server URL             InfraDash server URL (e.g. https://dash.example.com)
  --name NAME              asset display name (default: hostname)
  --docker yes|no|ask      grant Docker access (root-equivalent), default ask
  --proxmox yes|no|auto    Proxmox VE integration, default auto (detected)
  --insecure-http          allow a plain http:// server URL
  --tls-fingerprint HEX    pin the server certificate (SHA-256, colons optional)
  --reenroll               replace an existing enrollment
  --uninstall              remove the agent, its configuration and user
  --purge-proxmox-token    delete the Proxmox API token (alone or with --uninstall)
  --yes, -y                non-interactive: accept defaults, never prompt
  --plain                  line-based output instead of the full-screen UI
  --no-animations          disable motion in the full-screen UI
  --version                print the installer version
  --help, -h               show this help

Re-running the installer is safe: it upgrades the agent and keeps the enrollment.
Log file: /var/log/infradash-installer.log
`
