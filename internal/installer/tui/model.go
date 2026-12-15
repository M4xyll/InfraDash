package tui

import (
	"context"
	"math/rand/v2"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/infradash/infradash/internal/installer/session"
	"github.com/infradash/infradash/internal/installer/steps"
)

type screen int

const (
	screenSplash screen = iota
	screenWelcome
	screenChecks
	screenConfigure
	screenReview
	screenInstall
	screenDone
)

// Exit codes returned by the program.
const (
	ExitOK       = 0
	ExitFailed   = 1
	ExitCanceled = 130
)

// Model is the root Bubble Tea model.
type Model struct {
	sess *session.Session
	ctx  context.Context
	now  func() time.Time
	rng  *rand.Rand

	theme theme
	keys  keyMap
	help  help.Model
	spin  spinner.Model

	width, height int
	screen        screen
	animate       bool
	ticking       bool // a frame tick is scheduled
	spinning      bool // a spinner tick is scheduled

	splash   splashState
	crumbs   breadcrumb
	entrance spring // card slide-in offset in rows

	checks  checksState
	form    formState
	install installState
	done    doneState

	opts      steps.Options // options of the prepared/current run
	plan      []steps.StepInfo
	engine    *steps.Engine
	engineCh  chan steps.Event
	reviewErr string
	run       *engineRun
	gen       int

	exitCode int
}

// Option customises a Model (tests).
type Option func(*Model)

// WithClock overrides the time source used by animations.
func WithClock(now func() time.Time) Option { return func(m *Model) { m.now = now } }

// WithSize sets an initial terminal size (tests).
func WithSize(w, h int) Option { return func(m *Model) { m.width, m.height = w, h } }

// New builds the model for a session.
func New(ctx context.Context, sess *session.Session, opts ...Option) *Model {
	m := &Model{
		sess:     sess,
		ctx:      ctx,
		now:      time.Now,
		rng:      rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0x1dda5)),
		keys:     defaultKeys(),
		help:     help.New(),
		animate:  sess.Animations,
		opts:     sess.Options.Normalized(),
		exitCode: ExitCanceled,
	}
	for _, o := range opts {
		o(m)
	}
	m.applyTheme(newTheme(colorprofile.TrueColor, true))
	m.spin = spinner.New(spinner.WithSpinner(spinner.MiniDot))
	m.crumbs = newBreadcrumb(m.crumbLabels())
	m.entrance = newSpring(7, 0.7, 0)
	m.splash = newSplash(m.now())
	if !m.animate {
		m.screen = screenWelcome
	}
	return m
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.ensureMotion())
}

// ExitCode returns the process exit code after the program ended.
func (m *Model) ExitCode() int { return m.exitCode }

func (m *Model) applyTheme(t theme) {
	m.theme = t
	hs := help.DefaultStyles(t.dark)
	hs.ShortKey = hs.ShortKey.Foreground(t.muted)
	hs.ShortDesc = hs.ShortDesc.Foreground(t.subtle)
	hs.ShortSeparator = hs.ShortSeparator.Foreground(t.faint)
	m.help.Styles = hs
	if m.form.fields != nil {
		m.form = newFormKeepingValues(m.form, m.sess, t)
	}
}

// crumbLabels depends on the flow: uninstalls have no configuration.
func (m *Model) crumbLabels() []string {
	if m.opts.Mode() == steps.ModeInstall {
		return []string{"Welcome", "Checks", "Configure", "Review", "Install", "Done"}
	}
	return []string{"Welcome", "Checks", "Review", "Uninstall", "Done"}
}

// crumbIndex maps a screen to its breadcrumb position.
func (m *Model) crumbIndex(s screen) int {
	idx := map[screen]int{screenSplash: 0, screenWelcome: 0, screenChecks: 1, screenConfigure: 2, screenReview: 3, screenInstall: 4, screenDone: 5}[s]
	if m.opts.Mode() != steps.ModeInstall && idx >= 2 {
		idx--
	}
	return idx
}

// needsFrames reports whether the frame clock must keep ticking.
func (m *Model) needsFrames() bool {
	if !m.animate {
		return false
	}
	switch m.screen {
	case screenSplash:
		return true
	case screenChecks:
		if m.checks.animating(m.now()) {
			return true
		}
	case screenInstall:
		if !m.install.overall.settled() {
			return true
		}
	case screenDone:
		if m.done.burst.alive() || !m.done.reveal.settled() {
			return true
		}
	}
	return !m.crumbs.settled() || !m.entrance.settled()
}

// needsSpinner reports whether a spinner is visible.
func (m *Model) needsSpinner() bool {
	switch m.screen {
	case screenChecks:
		return m.checks.pending()
	case screenInstall:
		return m.install.running()
	}
	return false
}

// spinnerGlyph returns the current spinner frame (static without motion).
func (m *Model) spinnerGlyph() string {
	if !m.animate {
		return "•"
	}
	return m.spin.View()
}

// ensureMotion (re)starts the frame and spinner clocks when needed. It is
// called after every update; ticks are only scheduled while something moves.
func (m *Model) ensureMotion() tea.Cmd {
	var cmds []tea.Cmd
	if !m.ticking && m.needsFrames() {
		m.ticking = true
		cmds = append(cmds, frameCmd())
	}
	if m.animate && !m.spinning && m.needsSpinner() {
		m.spinning = true
		cmds = append(cmds, m.spin.Tick)
	}
	return tea.Batch(cmds...)
}

// onFrame advances every active animation by one frame.
func (m *Model) onFrame(now time.Time) tea.Cmd {
	m.ticking = false
	var cmd tea.Cmd
	switch m.screen {
	case screenSplash:
		if m.splash.advance(now) {
			cmd = m.leaveSplash()
		}
	case screenChecks:
		m.checks.advance(now, m.animate)
	case screenInstall:
		m.install.overall.step()
	case screenDone:
		m.done.reveal.step()
		if m.done.burst.alive() {
			m.done.burst.step()
		}
	}
	m.crumbs.step()
	m.entrance.step()
	return cmd
}

func (m *Model) onSpinner(msg spinner.TickMsg) tea.Cmd {
	if !m.needsSpinner() || !m.animate {
		m.spinning = false
		return nil
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	if m.screen == screenInstall {
		m.install.borderTick++
	}
	return cmd
}

// newFormKeepingValues rebuilds the form styles after a theme change while
// preserving what the user typed.
func newFormKeepingValues(old formState, sess *session.Session, t theme) formState {
	f := newForm(sess, t)
	f.server.SetValue(old.server.Value())
	f.token.SetValue(old.token.Value())
	f.name.SetValue(old.name.Value())
	f.docker, f.proxmox, f.reveal = old.docker, old.proxmox, old.reveal
	if f.reveal {
		f.reveal = false
		f.toggleReveal()
	}
	f.focus, f.touched = old.focus, old.touched
	f.applyFocus()
	f.validate()
	return f
}
