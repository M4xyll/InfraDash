package tui

import (
	"image/color"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	"github.com/infradash/infradash/internal/installer/format"
	"github.com/infradash/infradash/internal/installer/steps"
)

const logViewportHeight = 8

// installState renders the engine's progress.
type installState struct {
	tracker    *steps.Tracker
	overall    spring // smoothed overall fraction
	stepBar    progress.Model
	overallBar progress.Model
	logs       viewport.Model
	showLogs   bool
	follow     bool // keep the log scrolled to the bottom
	started    time.Time
	cancelling bool
	borderTick int
}

func newInstall(t theme, now time.Time) installState {
	s := installState{
		tracker: steps.NewTracker(2000),
		overall: newSpring(5, 0.9, 0),
		started: now,
		follow:  true,
	}
	s.stepBar = progress.New(progress.WithColors(t.gradient[0], t.gradient[2]), progress.WithoutPercentage(),
		progress.WithFillCharacters('━', '─'))
	s.stepBar.EmptyColor = t.faint
	s.overallBar = progress.New(progress.WithColors(t.gradient...), progress.WithoutPercentage(), progress.WithScaled(true))
	s.overallBar.EmptyColor = t.faint
	s.logs = viewport.New(viewport.WithHeight(logViewportHeight))
	s.logs.SoftWrap = true
	return s
}

func (s *installState) setWidth(w int) {
	s.stepBar.SetWidth(max(10, w-9))
	s.overallBar.SetWidth(max(10, w-8))
	s.logs.SetWidth(max(10, w-2))
}

// apply folds an engine event into the view state.
func (s *installState) apply(ev steps.Event, animate bool) {
	s.tracker.Apply(ev)
	s.overall.to(s.tracker.Overall())
	if !animate {
		s.overall.snap()
	}
	if _, ok := ev.(steps.StepLog); ok || isWarning(ev) {
		s.logs.SetContent(strings.Join(s.tracker.Logs, "\n"))
		if s.follow {
			s.logs.GotoBottom()
		}
	}
}

func isWarning(ev steps.Event) bool { _, ok := ev.(steps.StepWarning); return ok }

func (s *installState) running() bool { return !s.tracker.Finished }

func (m *Model) installView(width int) string {
	t := m.theme
	s := &m.install
	title := "Installing"
	if m.opts.Mode() != steps.ModeInstall {
		title = "Uninstalling"
	}
	if s.cancelling {
		title = "Cancelling…"
	}
	elapsed := format.Duration(m.now().Sub(s.started).Truncate(100 * time.Millisecond))
	head := t.title.Render(title) + t.subtleS.Render("  ·  "+elapsed)

	var rows []string
	for _, st := range s.tracker.Steps {
		if st.Info.ID == steps.StepSummary || st.Info.ID == steps.StepUninstallSummary {
			continue
		}
		rows = append(rows, m.stepRows(st, width)...)
	}
	rows = m.fitRows(rows)

	overall := s.overall.pos
	bar := s.overallBar.ViewAs(overall)
	pct := lipgloss.NewStyle().Foreground(t.text).Bold(true).Width(6).Align(lipgloss.Right).Render(format.Percent(overall))
	lines := []string{head, "", strings.Join(rows, "\n"), ""}
	if s.showLogs {
		lines = append(lines, m.logBox(width), "")
	}
	lines = append(lines, bar+pct)
	if w := s.tracker.Warnings(); len(w) > 0 && !s.showLogs {
		lines = append(lines, truncate(t.warningS.Render("! "+w[len(w)-1]), width))
	}
	return strings.Join(lines, "\n")
}

// stepRows renders a step line plus, for the running step, its progress line.
func (m *Model) stepRows(st steps.StepView, width int) []string {
	t := m.theme
	var icon string
	titleColor, meta := t.subtle, ""
	switch st.State {
	case steps.StatePending:
		icon = lipgloss.NewStyle().Foreground(t.faint).Render("·")
		titleColor = t.subtle
	case steps.StateRunning:
		icon = t.accentS.Render(m.spinnerGlyph())
		titleColor = t.text
		meta = st.Message
		if st.Transfer != nil {
			meta = transferMeta(*st.Transfer)
		}
	case steps.StateDone:
		icon = t.successS.Render("✓")
		titleColor = t.muted
		meta = st.Message
	case steps.StateSkipped:
		icon = lipgloss.NewStyle().Foreground(t.faint).Render("–")
		titleColor = t.faint
		meta = st.Message
	case steps.StateFailed:
		icon = t.dangerS.Render("✗")
		titleColor = t.danger
		if st.Err != nil {
			meta = st.Err.Error()
		}
	}
	titleW := 26
	left := " " + icon + "  " + lipgloss.NewStyle().Foreground(titleColor).Width(titleW).Render(st.Info.Title)
	right := ""
	if st.State == steps.StateDone && st.Elapsed > 0 {
		right = t.subtleS.Render(format.Duration(st.Elapsed))
	}
	metaW := max(0, width-lipgloss.Width(left)-lipgloss.Width(right)-2)
	metaStyle := t.mutedS
	if st.State == steps.StateSkipped {
		metaStyle = lipgloss.NewStyle().Foreground(t.faint)
	} else if st.State == steps.StateFailed {
		metaStyle = t.dangerS
	}
	metaText := metaStyle.Render(truncate(meta, metaW))
	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(metaText)-lipgloss.Width(right))
	rows := []string{left + metaText + strings.Repeat(" ", gap) + right}
	if st.State == steps.StateRunning && st.Fraction >= 0 && (st.Transfer != nil || st.Fraction > 0) {
		bar := m.install.stepBar.ViewAs(st.Fraction)
		rows = append(rows, "     "+bar+t.subtleS.Render(" "+format.Percent(st.Fraction)))
	}
	return rows
}

func transferMeta(tr steps.Transfer) string {
	parts := []string{format.Bytes(tr.Done)}
	if tr.Total > 0 {
		parts[0] += " / " + format.Bytes(tr.Total)
	}
	parts = append(parts, format.Rate(tr.BytesPerSec))
	if eta := format.ETA(tr.ETA); eta != "" {
		parts = append(parts, eta+" left")
	}
	return strings.Join(parts, " · ")
}

// fitRows keeps the step list within the available height by showing a
// window around the active step on small terminals.
func (m *Model) fitRows(rows []string) []string {
	budget := m.height - 18
	if m.install.showLogs {
		budget -= logViewportHeight + 3
	}
	budget = max(4, budget)
	if len(rows) <= budget {
		return rows
	}
	active := 0
	for i, st := range m.install.tracker.Steps {
		if st.State == steps.StateRunning || st.State == steps.StateFailed {
			active = i
		}
	}
	start := max(0, min(active-budget/2, len(rows)-budget))
	return rows[start : start+budget]
}

func (m *Model) logBox(width int) string {
	t := m.theme
	s := &m.install
	content := s.logs.View()
	if len(s.tracker.Logs) == 0 {
		content = t.subtleS.Render("No output yet.")
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.faint).
		Foreground(t.muted).
		Width(width).
		Render(content)
}

// borderColors returns the card border blend, rotated while installing.
func (m *Model) borderColors() []color.Color {
	t := m.theme
	c := append([]color.Color{}, t.gradient...)
	for i := len(t.gradient) - 2; i >= 0; i-- {
		c = append(c, t.gradient[i])
	}
	return c
}
