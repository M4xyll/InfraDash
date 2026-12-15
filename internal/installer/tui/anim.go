package tui

import (
	"math"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/harmonica"
)

// fps is the frame rate of the animation clock.
const fps = 60

// frameMsg drives every animation. Only one frame chain exists at a time.
type frameMsg struct{ at time.Time }

func frameCmd() tea.Cmd {
	return tea.Tick(time.Second/fps, func(t time.Time) tea.Msg { return frameMsg{at: t} })
}

// spring animates a scalar towards a target with Harmonica physics.
type spring struct {
	s      harmonica.Spring
	pos    float64
	vel    float64
	target float64
}

// newSpring returns a spring at rest. freq is the angular frequency (speed),
// damping < 1 overshoots (bouncy), 1 is critically damped.
func newSpring(freq, damping, start float64) spring {
	return spring{s: harmonica.NewSpring(harmonica.FPS(fps), freq, damping), pos: start, target: start}
}

// to sets a new target, keeping the current velocity (interruptible).
func (s *spring) to(target float64) { s.target = target }

// snap jumps to the target (used when animations are disabled).
func (s *spring) snap() { s.pos, s.vel = s.target, 0 }

// set jumps to a value and makes it the target.
func (s *spring) set(v float64) { s.pos, s.vel, s.target = v, 0, v }

func (s *spring) step() {
	if s.settled() {
		s.snap()
		return
	}
	s.pos, s.vel = s.s.Update(s.pos, s.vel, s.target)
}

// settled reports whether the spring is visually at rest.
func (s *spring) settled() bool {
	return math.Abs(s.pos-s.target) < 0.002 && math.Abs(s.vel) < 0.01
}
