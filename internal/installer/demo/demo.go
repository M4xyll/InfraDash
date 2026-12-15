// Package demo simulates a Proxmox host with Docker so the real installation
// engine can run end to end without root and without touching the system:
// files go to a throw-away directory, commands are emulated with realistic
// latencies and the InfraDash server is an in-memory HTTP transport.
// It powers the hidden --demo flag (showcase, screenshots, smoke tests).
package demo

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/infradash/infradash/internal/installer/steps"
)

// Demo defaults shown in the UI.
const (
	ServerURL    = "https://dash.example.com"
	Hostname     = "pve-node-01"
	AgentVersion = "1.4.2"
	AssetID      = "6b1d3c3e-9a7f-4c55-8f0e-2b4e1d9c7a10"
	// Token is a syntactically valid, obviously fake enrollment token.
	Token = "ide_DemoDemoDemoDemoDemoDemoDemoDemoDemoDemo"
)

// Config tunes the simulation.
type Config struct {
	// Speed multiplies the simulated pace (1 = realistic, 50 = tests).
	Speed float64
	// FailOnce makes the first attempt of a step fail, to showcase the
	// failure screen and retry: "checksum", "enroll" or "verify".
	FailOnce string
}

// Demo is a simulated host.
type Demo struct {
	System *steps.System
	Paths  steps.Paths
	Root   string
}

// New builds a simulated host in a fresh temporary directory.
func New(cfg Config) (*Demo, error) {
	if cfg.Speed <= 0 {
		cfg.Speed = 1
	}
	root, err := os.MkdirTemp("", "infradash-demo-")
	if err != nil {
		return nil, err
	}
	paths := steps.DefaultPaths()
	fsys := &demoFS{OSFS: steps.OSFS{Root: root}}
	if err := populate(fsys, paths); err != nil {
		_ = os.RemoveAll(root)
		return nil, fmt.Errorf("demo root: %w", err)
	}
	arch := runtime.GOARCH
	if !steps.SupportedArch(arch) {
		arch = "amd64"
	}
	clock := newScaledClock(cfg.Speed)
	st := &state{cfg: cfg, fs: fsys, paths: paths, clock: clock}
	transport, err := newTransport(st, arch)
	if err != nil {
		_ = os.RemoveAll(root)
		return nil, err
	}
	sys := &steps.System{
		FS:        fsys,
		Runner:    &runner{st: st},
		Clock:     clock,
		Transport: transport,
		EUID:      func() int { return 0 },
		GOOS:      "linux",
		GOARCH:    arch,
		Hostname:  func() (string, error) { return Hostname, nil },
	}
	return &Demo{System: sys, Paths: paths, Root: root}, nil
}

// Close removes the simulated root.
func (d *Demo) Close() error { return os.RemoveAll(d.Root) }

// Options returns demo defaults for any value the user did not provide.
func Options(o steps.Options) steps.Options {
	if o.ServerURL == "" {
		o.ServerURL = ServerURL
	}
	if o.Token.IsZero() {
		o.Token = Token
	}
	return o
}

// scaled converts a realistic duration to the configured pace.
func (s *state) scaled(d time.Duration) time.Duration {
	return time.Duration(float64(d) / s.cfg.Speed)
}

// scaledClock runs Speed times faster than the wall clock, so the engine's
// polling and the simulated host stay consistent at any pace.
type scaledClock struct {
	origin time.Time
	speed  float64
}

func newScaledClock(speed float64) *scaledClock {
	return &scaledClock{origin: time.Now(), speed: speed}
}

// Now implements steps.Clock.
func (c *scaledClock) Now() time.Time {
	return c.origin.Add(time.Duration(float64(time.Since(c.origin)) * c.speed))
}

// After implements steps.Clock.
func (c *scaledClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	time.AfterFunc(time.Duration(float64(d)/c.speed), func() { ch <- c.Now() })
	return ch
}

// demoFS is an OSFS whose Chown is a no-op (the demo runs unprivileged).
type demoFS struct {
	steps.OSFS
}

// Chown implements steps.FS without changing ownership.
func (f *demoFS) Chown(name string, _, _ int) error {
	_, err := f.Stat(name)
	return err
}
