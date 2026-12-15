// Package session carries everything a user interface needs to drive the
// installation engine: options, the (real or simulated) system, the detected
// environment, the log file and presentation preferences. It keeps the TUI
// and the plain renderer free of wiring code.
package session

import (
	"context"

	"github.com/infradash/infradash/internal/installer/steps"
)

// Session is one invocation of the installer.
type Session struct {
	Options steps.Options
	System  *steps.System
	Paths   steps.Paths
	Env     *steps.Environment

	// Log receives a transcript of every event (nil when unavailable).
	Log     *steps.LogSink
	LogPath string

	Version     string // installer version
	Demo        bool
	Interactive bool // a user can answer prompts
	Animations  bool // motion enabled (false with --no-animations)
}

// Redetect refreshes the environment (after a failed attempt changed the
// host, before a retry).
func (s *Session) Redetect(ctx context.Context) {
	s.Env = steps.Detect(ctx, s.System, s.Paths)
}

// NeedsToken reports whether the current options require an enrollment token.
func (s *Session) NeedsToken() bool {
	return s.Options.Mode() == steps.ModeInstall && (s.Options.Reenroll || !s.Env.Existing.Enrolled)
}

// DefaultServerURL returns the server to pre-fill: the flag, else the server
// of an existing enrollment.
func (s *Session) DefaultServerURL() string {
	if s.Options.ServerURL != "" {
		return s.Options.ServerURL
	}
	return s.Env.Existing.ServerURL
}

// NewEngine builds an engine for the given options, wiring the log sink in.
func (s *Session) NewEngine(ctx context.Context, opts steps.Options, sink steps.Sink) (*steps.Engine, error) {
	var logSink steps.Sink
	if s.Log != nil {
		logSink = s.Log
	}
	paths := s.Paths
	return steps.NewEngine(ctx, steps.Config{
		Options: opts,
		System:  s.System,
		Env:     s.Env,
		Paths:   &paths,
		Sink:    steps.MultiSink(sink, logSink),
	})
}

// LogPathOrHint returns the log path for display.
func (s *Session) LogPathOrHint() string {
	if s.Log == nil {
		return "(log file unavailable)"
	}
	return s.LogPath
}
