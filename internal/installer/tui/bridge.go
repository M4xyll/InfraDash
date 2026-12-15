package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/infradash/infradash/internal/installer/steps"
)

// engineEventMsg carries one engine event into Update.
type engineEventMsg struct {
	gen int
	ev  steps.Event
}

// engineClosedMsg tells the model the engine goroutine has exited.
type engineClosedMsg struct{ gen int }

// serverProbeMsg is the result of the asynchronous server check.
type serverProbeMsg struct {
	gen  int
	info steps.ServerInfo
	err  error
}

// finishMsg moves from the install screen to the result screen after the
// final frame has been shown for a moment.
type finishMsg struct{ gen int }

// engineRun is an installation running in a goroutine. The engine writes
// events to ch (buffered); the model pulls them one at a time with next(),
// so the UI never blocks and the engine is naturally paced by the UI.
type engineRun struct {
	gen    int
	ch     chan steps.Event
	cancel context.CancelFunc
	done   chan struct{}
}

// newEngineChannel returns the channel an engine should emit into.
func newEngineChannel() chan steps.Event { return make(chan steps.Event, 256) }

// startRun launches eng.Run in a goroutine.
func startRun(parent context.Context, eng *steps.Engine, ch chan steps.Event, gen int) (*engineRun, tea.Cmd) {
	ctx, cancel := context.WithCancel(parent)
	r := &engineRun{gen: gen, ch: ch, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(r.done)
		defer close(ch)
		_, _ = eng.Run(ctx)
	}()
	return r, r.next()
}

// next waits for the following event.
func (r *engineRun) next() tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-r.ch
		if !ok {
			return engineClosedMsg{gen: r.gen}
		}
		return engineEventMsg{gen: r.gen, ev: ev}
	}
}

// stop cancels the run and waits (bounded) for the engine to clean up.
func (r *engineRun) stop(timeout time.Duration) {
	if r == nil {
		return
	}
	r.cancel()
	// Drain so the engine never blocks on a full channel while exiting.
	go func() {
		for range r.ch {
		}
	}()
	select {
	case <-r.done:
	case <-time.After(timeout):
	}
}

// probeServerCmd runs the connectivity check off the UI goroutine.
func probeServerCmd(ctx context.Context, sys *steps.System, opts steps.Options, gen int) tea.Cmd {
	return func() tea.Msg {
		info, err := steps.ProbeServer(ctx, sys, opts)
		return serverProbeMsg{gen: gen, info: info, err: err}
	}
}
