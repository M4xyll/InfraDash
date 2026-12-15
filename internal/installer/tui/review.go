package tui

import (
	"fmt"
	"strings"

	"github.com/infradash/infradash/internal/installer/steps"
)

func (m *Model) reviewView(width int) string {
	t := m.theme
	mode := m.opts.Mode()
	title, intro := "Review", "The installer will:"
	if mode != steps.ModeInstall {
		title, intro = "Review", "The uninstaller will:"
	}
	lines := []string{t.title.Render(title), t.mutedS.Render(intro), ""}
	n := 0
	for _, s := range m.plan {
		if s.ID == steps.StepSummary || s.ID == steps.StepUninstallSummary {
			continue
		}
		text := s.Description
		if text == "" {
			text = s.Title
		}
		if s.WillSkip {
			lines = append(lines, truncate(t.subtleS.Render("   –  "+text), width))
			continue
		}
		n++
		num := t.accentS.Render(fmt.Sprintf("%3d", n))
		style := t.body
		if mode != steps.ModeInstall {
			num = t.dangerS.Render(fmt.Sprintf("%3d", n))
		}
		if s.ID == steps.StepDocker && m.opts.Docker == steps.ChoiceYes {
			text += "  " + t.warningS.Render("!")
		}
		lines = append(lines, truncate(num+"  "+style.Render(text), width))
	}
	lines = append(lines, "")
	if mode == steps.ModeInstall {
		lines = append(lines, t.mutedS.Render("Re-running later is safe: it upgrades the agent and keeps the enrollment."))
	} else {
		lines = append(lines, t.warningS.Render("The asset and its history stay in the dashboard: revoke the agent there."))
	}
	if m.reviewErr != "" {
		lines = append(lines, "", t.dangerS.Render("✗ "+m.reviewErr))
	}
	return strings.Join(lines, "\n")
}
