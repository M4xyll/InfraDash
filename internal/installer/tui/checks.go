package tui

import (
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/infradash/infradash/internal/installer/steps"
)

// Stagger timing of the checklist.
const (
	checkStagger = 95 * time.Millisecond  // delay between rows appearing
	checkResolve = 300 * time.Millisecond // minimum spinner time per row
)

type checkRow struct {
	check     steps.Check
	waiting   bool // result not known yet (server probe in flight)
	appearAt  time.Time
	resolveAt time.Time
	resolved  bool
	pop       spring // 0 → 1 when the result lands
}

type checksState struct {
	rows     []checkRow
	selected int
	probeGen int
}

// newChecks builds the checklist; serverKnown adds a pending server row.
func newChecks(local []steps.Check, server *steps.Check, now time.Time, animate bool) checksState {
	var cs checksState
	all := local
	if server != nil {
		all = append(append([]steps.Check{}, local...), *server)
	}
	for i, c := range all {
		row := checkRow{check: c, pop: newSpring(14, 0.42, 1)}
		row.appearAt = now.Add(time.Duration(i) * checkStagger)
		row.resolveAt = row.appearAt.Add(checkResolve)
		if !animate {
			row.appearAt, row.resolveAt = now, now
		}
		cs.rows = append(cs.rows, row)
	}
	return cs
}

// markWaiting flags the row with the given id as awaiting an async result.
func (cs *checksState) markWaiting(id string) {
	for i := range cs.rows {
		if cs.rows[i].check.ID == id {
			cs.rows[i].waiting = true
		}
	}
}

// setResult stores an async result (server probe).
func (cs *checksState) setResult(c steps.Check, now time.Time, animate bool) {
	for i := range cs.rows {
		if cs.rows[i].check.ID == c.ID {
			cs.rows[i].check = c
			cs.rows[i].waiting = false
		}
	}
	cs.advance(now, animate)
}

// advance resolves rows whose time has come and steps their pop springs.
func (cs *checksState) advance(now time.Time, animate bool) {
	for i := range cs.rows {
		r := &cs.rows[i]
		if !r.resolved && !r.waiting && !now.Before(r.resolveAt) {
			r.resolved = true
			if animate {
				r.pop.set(0)
				r.pop.to(1)
			}
		}
		r.pop.step()
	}
}

// animating reports whether frames are needed (rows still to reveal or
// springs moving). Rows waiting on the network only need the spinner.
func (cs *checksState) animating(now time.Time) bool {
	for _, r := range cs.rows {
		if (!r.resolved && !r.waiting && now.Before(r.resolveAt)) || !r.pop.settled() {
			return true
		}
	}
	return false
}

// pending reports whether any visible row still shows a spinner.
func (cs *checksState) pending() bool {
	for _, r := range cs.rows {
		if !r.resolved {
			return true
		}
	}
	return false
}

func (cs *checksState) blocking() *steps.Check {
	for _, r := range cs.rows {
		// The server row is fixable in the next screen, so it never blocks here.
		if r.resolved && r.check.Blocking() && r.check.ID != steps.CheckIDServer {
			c := r.check
			return &c
		}
	}
	return nil
}

func (cs *checksState) canContinue() bool {
	return len(cs.rows) > 0 && !cs.pending() && cs.blocking() == nil
}

func (cs *checksState) move(delta int) {
	if len(cs.rows) == 0 {
		return
	}
	cs.selected = (cs.selected + delta + len(cs.rows)) % len(cs.rows)
}

func (m *Model) checksView(width int) string {
	t := m.theme
	now := m.now()
	labelW := 0
	for _, r := range m.checks.rows {
		labelW = max(labelW, lipgloss.Width(r.check.Label))
	}
	var lines []string
	for i, r := range m.checks.rows {
		if now.Before(r.appearAt) {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, m.checkLine(r, i == m.checks.selected, labelW, width))
	}

	body := []string{t.title.Render("System checks"), t.mutedS.Render("Making sure this host can run the agent."), "", strings.Join(lines, "\n"), ""}
	if sel := m.checks.selected; sel < len(m.checks.rows) && m.checks.rows[sel].resolved {
		body = append(body, m.checkDetail(m.checks.rows[sel].check, width))
	} else {
		body = append(body, "")
	}
	if b := m.checks.blocking(); b != nil {
		body = append(body, "", t.dangerS.Render("✗ This host cannot run the agent yet: fix the issue above, then re-run the installer."))
	}
	return strings.Join(body, "\n")
}

func (m *Model) checkLine(r checkRow, selected bool, labelW, width int) string {
	t := m.theme
	icon := m.spinnerGlyph()
	labelColor := t.muted
	if r.resolved {
		var c = t.success
		switch r.check.Status {
		case steps.CheckOK:
			icon = "✓"
		case steps.CheckInfo:
			icon, c = "•", t.subtle
		case steps.CheckWarn:
			icon, c = "!", t.warning
		case steps.CheckFail:
			icon, c = "✗", t.danger
		}
		p := r.pop.pos
		// Pop: the icon flashes bright then settles into its colour.
		icon = lipgloss.NewStyle().Foreground(lerpColor(t.white, c, clamp01(p))).Bold(true).Render(icon)
		labelColor = t.text
	} else {
		icon = t.accentS.Render(icon)
	}
	// Spring overshoot nudges the row horizontally (base indent 1 cell).
	shift := 1 + int(math.Round((1-r.pop.pos)*3))
	shift = max(0, min(shift, 4))
	pointer := " "
	if selected {
		pointer = t.accentS.Render("›")
	}
	label := lipgloss.NewStyle().Foreground(labelColor).Width(labelW).Render(r.check.Label)
	detail := r.check.Detail
	if !r.resolved {
		detail = "checking…"
		if r.check.ID == steps.CheckIDServer {
			detail = "contacting " + m.opts.ServerURL + "…"
		}
	}
	line := pointer + strings.Repeat(" ", shift) + icon + "  " + label + "   " + t.mutedS.Render(detail)
	return truncate(line, width)
}

func (m *Model) checkDetail(c steps.Check, width int) string {
	t := m.theme
	text := c.Label + ": " + c.Detail
	if c.Hint != "" {
		text += "\n" + c.Hint
	}
	color := t.faint
	switch c.Status {
	case steps.CheckWarn:
		color = t.warning
	case steps.CheckFail:
		color = t.danger
	}
	return lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(color).
		Foreground(t.muted).
		PaddingLeft(1).
		Width(width).
		Render(text)
}
