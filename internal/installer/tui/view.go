package tui

import (
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/infradash/infradash/internal/installer/format"
	"github.com/infradash/infradash/internal/installer/steps"
)

const (
	maxCardWidth = 84
	minCardWidth = 44
	cardPadX     = 2
)

// View implements tea.Model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "InfraDash · agent installer"
	switch {
	case m.screen == screenInstall && m.install.tracker != nil:
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarDefault, int(m.install.tracker.Overall()*100))
	case m.screen == screenDone && m.done.err != nil:
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarError, 100)
	default:
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarNone, 0)
	}
	return v
}

func (m *Model) render() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.screen == screenSplash {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.splashView())
	}
	out := m.place(m.block())
	if m.screen == screenDone && m.done.burst.alive() {
		out = m.done.burst.overlay(out, m.width, m.height, m.theme.surface)
	}
	return out
}

// block is the card plus the help line under it.
func (m *Model) block() string {
	helpLine := m.help.View(m.helpFor())
	return lipgloss.JoinVertical(lipgloss.Center, m.cardView(), "", helpLine)
}

// place centres the block, applying the entrance slide offset.
func (m *Model) place(block string) string {
	lines := strings.Split(block, "\n")
	top := max(0, (m.height-len(lines))/2) + int(math.Round(m.entrance.pos))
	left := max(0, (m.width-lipgloss.Width(block))/2)
	pad := strings.Repeat(" ", left)
	var b strings.Builder
	b.WriteString(strings.Repeat("\n", top))
	for i, l := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(pad + l)
	}
	return b.String()
}

func (m *Model) cardWidth() int {
	return max(minCardWidth, min(maxCardWidth, m.width-2))
}

// innerWidth is the usable content width inside the card.
func (m *Model) innerWidth() int { return m.cardWidth() - 2 - 2*cardPadX }

func (m *Model) cardView() string {
	t := m.theme
	inner := m.innerWidth()
	content := lipgloss.JoinVertical(lipgloss.Left,
		m.headerView(inner), "",
		m.crumbs.view(t, inner), "",
		m.bodyView(inner),
	)
	style := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, cardPadX).Width(m.cardWidth())
	switch {
	case m.screen == screenDone && m.done.err != nil:
		style = style.BorderForeground(t.danger)
	case t.rich():
		style = style.BorderForegroundBlend(m.borderColors()...)
		if m.screen == screenInstall {
			// The gradient slowly travels around the card while working.
			style = style.BorderForegroundBlendOffset(m.install.borderTick)
		}
	default:
		style = style.BorderForeground(t.gradient[1])
	}
	return style.Render(content)
}

func (m *Model) headerView(width int) string {
	t := m.theme
	brand := gradientText("◆ InfraDash", t.gradient[:3], true)
	if !t.rich() {
		brand = t.accentS.Render("◆ InfraDash")
	}
	left := brand + t.subtleS.Render("  agent installer")
	right := t.subtleS.Render(format.Version(m.sess.Version))
	if m.opts.Mode() != steps.ModeInstall {
		right = t.dangerS.Render("uninstall") + "  " + right
	}
	if m.sess.Demo {
		right = t.demoBadge.Render("DEMO") + " " + right
	}
	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func (m *Model) bodyView(width int) string {
	switch m.screen {
	case screenWelcome:
		return m.welcomeView(width)
	case screenChecks:
		return m.checksView(width)
	case screenConfigure:
		return m.formView(width)
	case screenReview:
		return m.reviewView(width)
	case screenInstall:
		return m.installView(width)
	case screenDone:
		return m.doneView(width)
	}
	return ""
}

// celebrationOrigin returns the screen position of the success icon, from
// the same layout maths as place().
func (m *Model) celebrationOrigin() (float64, float64) {
	block := m.block()
	lines := strings.Count(block, "\n") + 1
	top := max(0, (m.height-lines)/2)
	left := max(0, (m.width-lipgloss.Width(block))/2)
	// border + padding + header + blank + 2 breadcrumb rows + blank.
	row := top + 1 + 1 + 1 + 1 + 2 + 1
	col := left + 1 + cardPadX + 1
	return float64(col + 8), float64(row)
}

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(s, width, "…")
}
