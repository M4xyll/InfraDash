// Package update implements the agent's self-update: it asks the server which
// agent build it distributes (GET /api/agent/v1/update), compares it with the
// running version, downloads the binary, verifies its SHA-256 digest and
// atomically replaces the running executable. The service manager (systemd,
// Restart=always) then restarts the process into the new build.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/transport"
	"github.com/M4xyll/InfraDash/internal/agent/version"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// ErrRestart is returned by Agent.MaybeUpdate (and surfaces from runner.Run)
// when a new build was downloaded and swapped in: the caller must exit so the
// service manager restarts the agent into the new binary.
var ErrRestart = errors.New("agent update applied; restarting")

// Updater is the part of *Agent the runner depends on.
type Updater interface {
	MaybeUpdate(ctx context.Context) error
}

// Agent checks for and applies self-updates. MaybeUpdate keeps its own
// schedule: it does nothing before CheckInterval has elapsed since the last
// check, so the runner can call it after every successful report.
type Agent struct {
	client   *transport.Client
	current  string
	interval time.Duration
	next     time.Time // next scheduled check
	log      *slog.Logger
	now      func() time.Time
	exePath  string // resolved once; "" = runtime default

	info    *protocol.UpdateInfo // last Check result
	checked bool
}

// Options configures an Agent.
type Options struct {
	Client        *transport.Client
	Current       string        // running version ("dev" never triggers an update)
	CheckInterval time.Duration // between checks; <= 0 → 6 h
	Logger        *slog.Logger
}

// New validates opts and builds an Agent.
func New(opts Options) *Agent {
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	interval := opts.CheckInterval
	if interval <= 0 {
		interval = DefaultCheckInterval
	}
	return &Agent{
		client: opts.Client, current: version.Sanitize(opts.Current),
		interval: interval, log: log, now: time.Now,
	}
}

// DefaultCheckInterval is used when Options.CheckInterval is not set.
const DefaultCheckInterval = 6 * time.Hour

// MaybeUpdate checks for a newer build at most every CheckInterval and applies
// it. It returns ErrRestart after a successful swap; every other return value
// (nil or error) means the caller keeps running.
func (a *Agent) MaybeUpdate(ctx context.Context) error {
	now := a.now()
	if now.Before(a.next) {
		return nil
	}
	a.next = now.Add(a.interval)
	if err := a.Check(ctx); err != nil {
		return err
	}
	if ok, _ := a.Available(); !ok {
		return nil
	}
	a.log.Info("new agent build available", "current", a.current, "new", a.info.Version)
	if err := a.Apply(ctx); err != nil {
		return err
	}
	a.log.Info("agent binary replaced; the service manager will restart it", "new", a.info.Version)
	return ErrRestart
}

// Check queries the server for the build it distributes for this platform,
// ignoring the schedule (the CLI always wants a fresh answer).
func (a *Agent) Check(ctx context.Context) error {
	info, err := a.client.UpdateCheck(ctx, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return fmt.Errorf("update check: %w", err)
	}
	a.info, a.checked = info, true
	if !IsNewer(a.current, info.Version) {
		a.log.Debug("agent is up to date", "version", a.current, "server_version", info.Version)
	}
	return nil
}

// Available reports whether the last Check found a strictly newer build and
// returns its version ("" otherwise). Check must have succeeded first.
func (a *Agent) Available() (bool, string) {
	if !a.checked || !IsNewer(a.current, a.info.Version) {
		return false, ""
	}
	return true, a.info.Version
}

// Apply downloads the build returned by the last Check, verifies its SHA-256
// digest and replaces the running executable. The caller must restart the
// process afterwards.
func (a *Agent) Apply(ctx context.Context) error {
	if !a.checked {
		return errors.New("update: nothing checked yet")
	}
	if err := a.apply(ctx, a.info); err != nil {
		return err
	}
	a.log.Info("agent binary replaced; restart to run the new build", "new", a.info.Version)
	return nil
}

// apply downloads info's binary, verifies its digest and replaces the running
// executable. On failure the running binary is untouched.
func (a *Agent) apply(ctx context.Context, info *protocol.UpdateInfo) error {
	exe := a.exePath
	if exe == "" {
		p, err := os.Executable()
		if err != nil {
			return fmt.Errorf("update: resolve executable: %w", err)
		}
		exe = p
	}
	if runtime.GOOS == "windows" {
		return errors.New("update: self-update is not supported on windows (the running image cannot be replaced)")
	}
	if info.SHA256 == "" || info.Size <= 0 || info.Size > protocol.MaxUpdateBytes {
		return fmt.Errorf("update: server announced an invalid artifact (size %d)", info.Size)
	}

	tmp, err := os.CreateTemp(filepath.Dir(exe), ".infradash-agent.update-*")
	if err != nil {
		return fmt.Errorf("update: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(tmpName)
		}
	}()

	hash := sha256.New()
	if err := a.client.Download(ctx, info.DownloadURL, protocol.MaxUpdateBytes, io.MultiWriter(tmp, hash)); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("update: download: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("update: write temp file: %w", err)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != strings.ToLower(info.SHA256) {
		return fmt.Errorf("update: checksum mismatch: got %s, want %s", got, info.SHA256)
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		return fmt.Errorf("update: chmod temp file: %w", err)
	}
	// Atomic on one filesystem: a crash mid-swap leaves either the old or the
	// new binary, never a partial one.
	if err := os.Rename(tmpName, exe); err != nil {
		return fmt.Errorf("update: replace %s: %w", exe, err)
	}
	remove = false
	return nil
}

// IsNewer reports whether candidate is a strictly newer release than current.
// Dotted numeric cores compare numerically with missing parts as zero; a
// non-numeric build ("dev", "3.1-dirty") never triggers an update.
func IsNewer(current, candidate string) bool {
	cur, ok := numericCore(current)
	next, ok2 := numericCore(candidate)
	if !ok || !ok2 {
		return false
	}
	for i := 0; i < max(len(cur), len(next)); i++ {
		var a, b int
		if i < len(cur) {
			a = cur[i]
		}
		if i < len(next) {
			b = next[i]
		}
		if b != a {
			return b > a
		}
	}
	return false
}

// numericCore parses "v3.1.0" into [3,1,0]; any other shape (dev, suffixes,
// empty) reports ok=false so it can never trigger a downgrade or a loop.
func numericCore(v string) ([]int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return nil, false
	}
	parts := strings.Split(v, ".")
	out := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}
