package tui

import (
	"errors"
	"image/color"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/infradash/infradash/internal/installer/steps"
)

// redetectedMsg carries a fresh environment (before a retry or an edit).
type redetectedMsg struct {
	env  *steps.Environment
	then screen // screenInstall = retry, screenConfigure = edit
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	return m, tea.Batch(cmd, m.ensureMotion())
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
	case tea.ColorProfileMsg:
		m.applyTheme(newTheme(msg.Profile, m.theme.dark))
	case tea.BackgroundColorMsg:
		m.applyTheme(newTheme(m.theme.profile, msg.IsDark()))
	case frameMsg:
		return m.onFrame(msg.at)
	case spinner.TickMsg:
		return m.onSpinner(msg)
	case serverProbeMsg:
		if msg.gen == m.checks.probeGen {
			m.checks.setResult(steps.ServerCheck(msg.info, msg.err), m.now(), m.animate)
		}
	case engineEventMsg:
		return m.onEngineEvent(msg)
	case finishMsg:
		if msg.gen == m.gen {
			return m.finish()
		}
	case redetectedMsg:
		return m.onRedetected(msg)
	case tea.KeyPressMsg:
		return m.onKey(msg)
	case tea.PasteMsg:
		if m.screen == screenConfigure {
			return m.form.update(msg)
		}
	}
	return nil
}

func (m *Model) resize() {
	inner := m.innerWidth()
	m.help.SetWidth(inner)
	if m.form.fields != nil {
		m.form.setWidth(inner)
	}
	if m.install.tracker != nil {
		m.install.setWidth(inner)
	}
}

// leaveSplash shows the welcome card, sliding it up into place.
func (m *Model) leaveSplash() tea.Cmd {
	m.screen = screenWelcome
	if m.animate {
		m.entrance.set(3)
		m.entrance.to(0)
	}
	return nil
}

// goTo switches screens, moving the breadcrumb marker and running the
// entry logic of the destination.
func (m *Model) goTo(s screen) tea.Cmd {
	m.screen = s
	m.crumbs.setActive(m.crumbIndex(s), !m.animate)
	switch s {
	case screenChecks:
		return m.startChecks()
	case screenConfigure:
		if m.form.fields == nil {
			m.form = newForm(m.sess, m.theme)
		}
		m.form.setWidth(m.innerWidth())
	case screenReview:
		m.prepareReview()
	}
	return nil
}

func (m *Model) quit(code int) tea.Cmd {
	m.exitCode = code
	return tea.Quit
}

func (m *Model) onKey(k tea.KeyPressMsg) tea.Cmd {
	if k.String() == "ctrl+c" {
		return m.interrupt()
	}
	switch m.screen {
	case screenSplash:
		return m.leaveSplash()
	case screenWelcome:
		switch {
		case k.String() == "enter":
			return m.goTo(screenChecks)
		case key.Matches(k, m.keys.Quit), k.String() == "esc":
			return m.quit(ExitCanceled)
		}
	case screenChecks:
		return m.onChecksKey(k)
	case screenConfigure:
		return m.onFormKey(k)
	case screenReview:
		switch k.String() {
		case "enter":
			return m.startInstall()
		case "esc":
			if m.opts.Mode() == steps.ModeInstall {
				return m.goTo(screenConfigure)
			}
			return m.goTo(screenChecks)
		case "q":
			return m.quit(ExitCanceled)
		}
	case screenInstall:
		return m.onLogKeys(k)
	case screenDone:
		return m.onDoneKey(k)
	}
	return nil
}

func (m *Model) onChecksKey(k tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(k, m.keys.Up):
		m.checks.move(-1)
	case key.Matches(k, m.keys.Down):
		m.checks.move(1)
	case k.String() == "enter":
		if !m.checks.canContinue() {
			return nil
		}
		if m.opts.Mode() == steps.ModeInstall {
			return m.goTo(screenConfigure)
		}
		return m.goTo(screenReview)
	case k.String() == "r":
		return m.goTo(screenChecks)
	case k.String() == "esc":
		return m.goTo(screenWelcome)
	case k.String() == "q":
		return m.quit(ExitCanceled)
	}
	return nil
}

func (m *Model) onFormKey(k tea.KeyPressMsg) tea.Cmd {
	f := &m.form
	isToggle := f.focused() == fieldDocker || f.focused() == fieldProxmox
	switch k.String() {
	case "tab", "down":
		f.move(1)
		return nil
	case "shift+tab", "up":
		f.move(-1)
		return nil
	case "esc":
		return m.goTo(screenChecks)
	case "ctrl+r":
		if f.needToken {
			f.toggleReveal()
		}
		return nil
	case "enter":
		if f.focus < len(f.fields)-1 {
			f.move(1)
			return nil
		}
		if f.submit() {
			return m.goTo(screenReview)
		}
		return nil
	case "space", "left", "right", "h", "l":
		if isToggle {
			f.toggle()
			return nil
		}
	}
	if isToggle {
		return nil
	}
	return f.update(k)
}

func (m *Model) onLogKeys(k tea.KeyPressMsg) tea.Cmd {
	s := &m.install
	if key.Matches(k, m.keys.Logs) {
		s.showLogs = !s.showLogs
		s.follow = true
		s.logs.GotoBottom()
		return nil
	}
	if s.showLogs {
		var cmd tea.Cmd
		s.logs, cmd = s.logs.Update(k)
		s.follow = s.logs.AtBottom()
		return cmd
	}
	return nil
}

func (m *Model) onDoneKey(k tea.KeyPressMsg) tea.Cmd {
	if m.done.err == nil {
		if key.Matches(k, m.keys.Exit) {
			return m.quit(m.exitCode)
		}
		return nil
	}
	switch k.String() {
	case "r":
		return m.redetect(screenInstall)
	case "e":
		if m.opts.Mode() == steps.ModeInstall {
			return m.redetect(screenConfigure)
		}
	case "q", "esc", "enter":
		return m.quit(m.exitCode)
	default:
		return m.onLogKeys(k)
	}
	return nil
}

// interrupt handles ctrl+c: cancel a running installation first (a second
// press quits), otherwise quit.
func (m *Model) interrupt() tea.Cmd {
	if m.screen == screenInstall && m.install.running() {
		if m.install.cancelling {
			return m.quit(ExitCanceled)
		}
		m.install.cancelling = true
		if m.run != nil {
			m.run.cancel()
		}
		return nil
	}
	if m.screen == screenDone {
		return m.quit(m.exitCode)
	}
	return m.quit(ExitCanceled)
}

// redetect refreshes the environment off the UI goroutine, then continues.
func (m *Model) redetect(then screen) tea.Cmd {
	sys, paths, ctx := m.sess.System, m.sess.Paths, m.ctx
	return func() tea.Msg { return redetectedMsg{env: steps.Detect(ctx, sys, paths), then: then} }
}

func (m *Model) onRedetected(msg redetectedMsg) tea.Cmd {
	m.sess.Env = msg.env
	if msg.then == screenConfigure {
		m.form = newFormKeepingValues(m.form, m.sess, m.theme)
		return m.goTo(screenConfigure)
	}
	m.prepareReview()
	if m.engine == nil {
		return m.goTo(screenReview)
	}
	return m.startInstall()
}

// startChecks (re)builds the checklist and probes the server when known.
func (m *Model) startChecks() tea.Cmd {
	opts := m.opts
	if m.form.fields != nil {
		opts = m.form.apply(opts)
	}
	local := steps.LocalChecks(m.sess.Env, opts)
	var server *steps.Check
	var cmd tea.Cmd
	gen := m.checks.probeGen + 1
	if opts.Mode() == steps.ModeInstall {
		c := steps.Check{ID: steps.CheckIDServer, Label: "InfraDash server", Status: steps.CheckInfo, Detail: "set in the next step"}
		if opts.ServerURL != "" {
			if err := steps.ValidateServerURL(opts.ServerURL, opts.InsecureHTTP); err != nil {
				c.Status, c.Detail = steps.CheckWarn, err.Error()
			} else {
				cmd = probeServerCmd(m.ctx, m.sess.System, opts, gen)
			}
		}
		server = &c
	}
	m.checks = newChecks(local, server, m.now(), m.animate)
	m.checks.probeGen = gen
	if cmd != nil {
		m.checks.markWaiting(steps.CheckIDServer)
	}
	// Without animations every row resolves at once (no frame clock runs).
	m.checks.advance(m.now(), m.animate)
	return cmd
}

// prepareReview builds the engine for the current options and its plan.
func (m *Model) prepareReview() {
	opts := m.opts
	if opts.Mode() == steps.ModeInstall && m.form.fields != nil {
		opts = m.form.apply(opts)
	}
	m.opts = opts
	ch := newEngineChannel()
	eng, err := m.sess.NewEngine(m.ctx, opts, steps.ChanSink(ch))
	if err != nil {
		m.engine, m.plan, m.reviewErr = nil, nil, validationMessage(err)
		return
	}
	m.engine, m.engineCh, m.plan, m.reviewErr = eng, ch, eng.Plan(), ""
}

func validationMessage(err error) string {
	if fes := steps.FieldErrors(err); len(fes) > 0 {
		return fes[0].Error()
	}
	return err.Error()
}

// startInstall launches the prepared engine.
func (m *Model) startInstall() tea.Cmd {
	if m.engine == nil {
		return nil
	}
	m.gen++
	m.install = newInstall(m.theme, m.now())
	m.install.setWidth(m.innerWidth())
	m.done = doneState{}
	cmd := m.goTo(screenInstall)
	run, next := startRun(m.ctx, m.engine, m.engineCh, m.gen)
	m.run, m.engine = run, nil
	return tea.Batch(cmd, next)
}

func (m *Model) onEngineEvent(msg engineEventMsg) tea.Cmd {
	if msg.gen != m.gen || m.run == nil {
		return nil
	}
	m.install.apply(msg.ev, m.animate)
	next := m.run.next()
	if _, ok := msg.ev.(steps.RunFinished); ok {
		// Let the last step and the full bar land before switching screens.
		delay := 650 * time.Millisecond
		if !m.animate {
			delay = 150 * time.Millisecond
		}
		gen := m.gen
		return tea.Batch(next, tea.Tick(delay, func(time.Time) tea.Msg { return finishMsg{gen: gen} }))
	}
	return next
}

// finish switches to the result screen and fires the celebration.
func (m *Model) finish() tea.Cmd {
	tr := m.install.tracker
	m.install.cancelling = false
	m.done = doneState{result: tr.Result, err: tr.Err, warnings: tr.Warnings(), reveal: newSpring(6, 0.5, 1)}
	if f, ok := tr.Failed(); ok {
		m.done.failed = f.Info.Title
	}
	switch {
	case tr.Err == nil:
		m.exitCode = ExitOK
	case errors.Is(tr.Err, steps.ErrCancelled):
		m.done.cancelled = true
		m.exitCode = ExitCanceled
	default:
		m.exitCode = ExitFailed
	}
	cmd := m.goTo(screenDone)
	if m.animate && tr.Err == nil {
		m.done.reveal.set(0)
		m.done.reveal.to(1)
		x, y := m.celebrationOrigin()
		palette := make([]color.Color, 0, len(m.theme.gradient)+2)
		palette = append(palette, m.theme.gradient...)
		palette = append(palette, m.theme.white, m.theme.warning)
		m.done.burst = newBurst(x, y, palette, m.rng)
	}
	return cmd
}
