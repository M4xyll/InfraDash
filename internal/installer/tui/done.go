package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/infradash/infradash/internal/installer/format"
	"github.com/infradash/infradash/internal/installer/plain"
	"github.com/infradash/infradash/internal/installer/steps"
)

// doneState is the final screen (success or failure).
type doneState struct {
	result    *steps.Result
	err       error
	failed    string // title of the failed step
	cancelled bool
	warnings  []string
	reveal    spring // 0 → 1 title entrance
	burst     *burst
}

func (m *Model) doneView(width int) string {
	if m.done.err != nil {
		return m.failureView(width)
	}
	return m.successView(width)
}

func (m *Model) successView(width int) string {
	t := m.theme
	d := &m.done
	res := d.result
	p := clamp01(d.reveal.pos)
	titleText, sub := "You're all set!", ""
	switch {
	case res.Mode == steps.ModeUninstall:
		titleText, sub = "Agent removed", "The service, binary, configuration and system user are gone."
	case res.Mode == steps.ModePurgeToken:
		titleText, sub = "Proxmox token removed", steps.ProxmoxTokenID+" no longer exists."
	case res.KeptEnroll:
		sub = res.AssetName + " is up to date and reporting to InfraDash."
	default:
		sub = res.AssetName + " is now reporting to InfraDash."
	}
	spacing := int(max(0, (1-d.reveal.pos)*3+0.5))
	title := lipgloss.NewStyle().Foreground(lerpColor(t.surface, t.success, p)).Bold(true).Render("✓  " + spread(titleText, spacing))
	lines := []string{title, t.mutedS.Render("   " + sub), ""}

	if res.Mode == steps.ModeInstall {
		lines = append(lines, m.summaryCard(res, width))
	} else if res.ServerURL != "" {
		lines = append(lines, t.mutedS.Render("Revoke the agent in the dashboard: ")+m.link(strings.TrimRight(res.ServerURL, "/")+"/agents"))
	}
	for _, w := range d.warnings {
		lines = append(lines, "", truncate(t.warningS.Render("! "+w), width))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) summaryCard(res *steps.Result, width int) string {
	t := m.theme
	const labelW, chrome = 12, 2 + 2*2 // border + horizontal padding
	valueW := max(8, width-chrome-labelW)
	var rows []string
	for _, kv := range plain.SummaryRows(res) {
		// Long values are shortened on screen; the link target stays whole.
		shown := truncate(kv[1], valueW)
		value := t.body.Render(shown)
		if kv[0] == "Dashboard" {
			value = m.linkText(kv[1], shown)
		}
		rows = append(rows, lipgloss.NewStyle().Foreground(t.subtle).Width(labelW).Render(kv[0])+value)
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.faint).
		Padding(0, 2).
		Render(strings.Join(rows, "\n"))
}

// link renders a clickable hyperlink (OSC 8) where supported.
func (m *Model) link(url string) string { return m.linkText(url, url) }

// linkText renders text as a hyperlink to url.
func (m *Model) linkText(url, text string) string {
	t := m.theme
	return lipgloss.NewStyle().Foreground(t.gradient[2]).Underline(true).Hyperlink(url).Render(text)
}

func (m *Model) failureView(width int) string {
	t := m.theme
	d := &m.done
	head := "Installation failed"
	if m.opts.Mode() != steps.ModeInstall {
		head = "Uninstall failed"
	}
	if d.cancelled {
		head = "Installation cancelled"
	}
	msg := d.err.Error()
	if d.failed != "" {
		msg = d.failed + ": " + msg
	}
	lines := []string{
		t.dangerS.Bold(true).Render("✗  " + head),
		lipgloss.NewStyle().Foreground(t.text).Width(width).Render("   " + msg),
		"",
	}
	label := lipgloss.NewStyle().Foreground(t.subtle).Width(8)
	if hint := steps.HintOf(d.err); hint != "" {
		lines = append(lines, joinLabel(label.Render("Hint"), lipgloss.NewStyle().Foreground(t.text).Width(width-8).Render(hint)))
	}
	lines = append(lines, joinLabel(label.Render("Log"), t.mutedS.Render(m.sess.LogPathOrHint())))
	if m.install.showLogs {
		lines = append(lines, "", m.logBox(width))
	}
	lines = append(lines, "", t.subtleS.Render("Re-running is safe: completed steps are detected and skipped."))
	return strings.Join(lines, "\n")
}

func joinLabel(label, value string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, label, value)
}

// finalSummary is printed on the normal screen after the TUI exits, so the
// outcome stays in the terminal scrollback.
func (m *Model) finalSummary() string {
	t := m.theme
	switch {
	case m.done.result != nil && m.done.result.Mode == steps.ModeInstall:
		r := m.done.result
		s := t.successS.Render("✓") + " InfraDash agent " + format.Version(r.AgentVersion) + " installed on " + t.title.Render(r.AssetName)
		if r.DashboardURL != "" {
			s += "\n  " + m.link(r.DashboardURL)
		}
		return s
	case m.done.result != nil && m.done.result.Mode == steps.ModePurgeToken:
		return t.successS.Render("✓") + " Proxmox API token " + steps.ProxmoxTokenID + " removed."
	case m.done.result != nil:
		s := t.successS.Render("✓") + " InfraDash agent removed from this host."
		if u := m.done.result.ServerURL; u != "" {
			s += "\n  Revoke it in the dashboard: " + m.link(strings.TrimRight(u, "/")+"/agents")
		}
		return s
	case m.done.err != nil:
		s := t.dangerS.Render("✗") + " " + m.done.err.Error()
		if hint := steps.HintOf(m.done.err); hint != "" {
			s += "\n  hint: " + hint
		}
		return s + "\n  log:  " + m.sess.LogPathOrHint()
	}
	return t.subtleS.Render("Installation cancelled — nothing was changed.")
}
