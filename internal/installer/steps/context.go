package steps

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// defaultCommandTimeout bounds every child process.
const defaultCommandTimeout = 2 * time.Minute

// Result summarises a successful run for the final screen.
type Result struct {
	Mode         Mode
	AssetID      string
	AssetName    string
	AgentID      string
	ServerURL    string
	DashboardURL string // <server>/assets/<asset_id>
	AgentVersion string
	Enrolled     bool // a new enrollment happened during this run
	KeptEnroll   bool // an existing enrollment was kept
	DockerAccess bool
	Proxmox      bool
	Upgraded     bool // the binary was replaced
	Warnings     []string
}

// ProxmoxToken is the read-only API token the agent uses, as set up by the
// Proxmox step for the settings step.
type ProxmoxToken struct {
	ID          string
	Secret      Secret // empty when the configured token is kept
	Fingerprint string // SHA-256 of the certificate pveproxy serves, openssl format
	// Custom marks a token configured for another endpoint than this node's
	// API: it is kept as is (no re-pin, no rotation).
	Custom bool
}

// Context is passed to every step: inputs (options, environment, system)
// plus the state produced by earlier steps.
type Context struct {
	Options Options
	Env     *Environment
	Sys     *System
	Paths   Paths

	redactor *Redactor
	sink     Sink
	current  StepID
	note     string
	http     *http.Client

	// State shared between steps.
	Server        ServerInfo
	ExpectedSHA   [32]byte
	DownloadPath  string // verified temporary file awaiting installation
	UpToDate      bool   // installed binary already matches the release
	BinaryChanged bool
	DockerGranted bool
	ProxmoxToken  *ProxmoxToken
	EnrolledNow   bool
	ServiceStart  time.Time
	Status        AgentStatus
	Result        Result
}

// NeedsEnrollment reports whether this run must enroll the host.
func (c *Context) NeedsEnrollment() bool {
	return c.Options.Reenroll || !c.Env.Existing.Enrolled
}

// ProxmoxWanted reports whether the Proxmox integration should be set up.
// "auto" on a re-run keeps an earlier explicit "no" (collectors.proxmox:
// false), so an upgrade with default flags never enables it behind the
// user's back.
func (c *Context) ProxmoxWanted() bool {
	switch c.Options.Proxmox {
	case ChoiceYes:
		return true
	case ChoiceNo:
		return false
	default:
		if !c.NeedsEnrollment() && c.Env.Existing.SettingsKnown && c.Env.Existing.Settings.Proxmox == "false" {
			return false
		}
		return c.Env.Proxmox.Detected
	}
}

// ProxmoxNeedsToken reports whether the Proxmox step must create (or
// rotate) the API token: on every enrollment, and when the kept
// configuration has none.
func (c *Context) ProxmoxNeedsToken() bool {
	return c.NeedsEnrollment() || !c.Env.Existing.SettingsKnown || !c.Env.Existing.Settings.ProxmoxToken
}

// DockerWanted reports whether Docker access should be granted. An
// unresolved "ask" is treated as "no": access is never granted by default.
func (c *Context) DockerWanted() bool {
	return c.Options.Docker == ChoiceYes && c.Env.Docker.Socket
}

// DockerGroup returns the group owning the Docker socket.
func (c *Context) DockerGroup() string {
	if c.Env.Docker.Group != "" {
		return c.Env.Docker.Group
	}
	return DefaultDockerGrp
}

func (c *Context) accounts() accounts { return accounts{sys: c.Sys, paths: c.Paths} }

func (c *Context) agent() agentCLI { return agentCLI{sys: c.Sys, path: c.Paths.Binary} }

// Logf emits a redacted detail line for the current step.
func (c *Context) Logf(format string, args ...any) {
	c.emit(StepLog{ID: c.current, Line: c.redactor.Redact(fmt.Sprintf(format, args...))})
}

// Warnf emits a warning for the current step and records it in the result.
func (c *Context) Warnf(format string, args ...any) {
	msg := c.redactor.Redact(fmt.Sprintf(format, args...))
	c.Result.Warnings = append(c.Result.Warnings, msg)
	c.emit(StepWarning{ID: c.current, Message: msg})
}

// Progress reports the running step's completion (fraction in [0,1], -1 unknown).
func (c *Context) Progress(fraction float64, message string) {
	c.emit(StepProgress{ID: c.current, Fraction: fraction, Message: c.redactor.Redact(message)})
}

func (c *Context) emit(e Event) {
	if c.sink != nil {
		c.sink.Emit(e)
	}
}

// Note sets the short message shown next to the current step when it completes.
func (c *Context) Note(format string, args ...any) {
	c.note = c.redactor.Redact(fmt.Sprintf(format, args...))
}

// AddSecret registers a value to mask in every log line from now on.
func (c *Context) AddSecret(s string) { c.redactor.Add(s) }

// Exec runs a command, logging its argv (never its environment) and its
// output line by line, redacted. Commands are bounded by a timeout.
func (c *Context) Exec(ctx context.Context, cmd Command) (CmdResult, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultCommandTimeout)
	defer cancel()
	c.Logf("$ %s", strings.Join(append([]string{cmd.Path}, cmd.Args...), " "))
	userOnLine := cmd.OnLine
	cmd.OnLine = func(line string) {
		c.Logf("  %s", line)
		if userOnLine != nil {
			userOnLine(line)
		}
	}
	res, err := c.Sys.Runner.Run(ctx, cmd)
	if err != nil && ctx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("%s timed out after %s", cmd.Path, defaultCommandTimeout)
	}
	return res, err
}

// ExecQuiet is like Exec but does not echo the command output (used when the
// output contains secrets that must not even be redacted-logged).
func (c *Context) ExecQuiet(ctx context.Context, cmd Command) (CmdResult, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultCommandTimeout)
	defer cancel()
	c.Logf("$ %s", strings.Join(append([]string{cmd.Path}, cmd.Args...), " "))
	cmd.OnLine = nil
	return c.Sys.Runner.Run(ctx, cmd)
}

// sleep waits for d or until ctx is done.
func (c *Context) sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.Sys.Clock.After(d):
		return nil
	}
}
