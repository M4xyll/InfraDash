package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/infradash/infradash/internal/installer/format"
	"github.com/infradash/infradash/internal/installer/steps"
)

func (m *Model) welcomeView(width int) string {
	t := m.theme
	env := m.sess.Env
	para := lipgloss.NewStyle().Foreground(t.muted).Width(width)

	var lines []string
	switch m.opts.Mode() {
	case steps.ModeUninstall:
		lines = append(lines, t.title.Render("Remove the InfraDash agent"), "",
			para.Render("This stops the service and deletes the agent binary, its configuration, its state and its system user."+
				m.purgeSentence()+" The asset and its history stay in your dashboard."))
	case steps.ModePurgeToken:
		lines = append(lines, t.title.Render("Remove the Proxmox API token"), "",
			para.Render("This deletes the read-only API token "+steps.ProxmoxTokenID+" used by the agent. The agent itself is left untouched."))
	default:
		lines = append(lines, t.title.Render("Install the InfraDash agent"), "",
			para.Render("A lightweight, read-only agent that streams this host's metrics and inventory to your dashboard. "+
				"It only makes outbound HTTPS requests: nothing ever listens on this machine."))
	}
	lines = append(lines, "")

	host := env.Hostname
	if host == "" {
		host = "unknown"
	}
	system := strings.TrimSpace(env.Distro)
	if system == "" {
		system = env.OS
	}
	rows := [][2]string{{"Host", host}, {"System", system + "  ·  " + env.Arch}}
	if m.opts.Mode() == steps.ModeInstall {
		server := m.opts.ServerURL
		if server == "" {
			server = t.subtleS.Render("set in the next steps")
		}
		rows = append(rows, [2]string{"Server", server})
	}
	for _, r := range rows {
		lines = append(lines, "  "+lipgloss.NewStyle().Foreground(t.subtle).Width(10).Render(r[0])+t.body.Render(truncate(r[1], width-12)))
	}

	if ex := env.Existing; ex.Any() && m.opts.Mode() == steps.ModeInstall {
		note := "An existing installation was found"
		if ex.Version != "" {
			note += " (" + format.Version(ex.Version) + ")"
		}
		note += ". "
		if ex.Enrolled && !m.opts.Reenroll {
			note += "The binary will be upgraded and the enrollment kept."
		} else if ex.Enrolled {
			note += "--reenroll: this host will be enrolled again."
		} else {
			note += "It will be repaired and enrolled."
		}
		lines = append(lines, "", lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, false, true).
			BorderForeground(t.info).Foreground(t.muted).PaddingLeft(1).Width(width).Render(note))
	}
	lines = append(lines, "", t.subtleS.Render("Press enter to run the system checks."))
	return strings.Join(lines, "\n")
}

func (m *Model) purgeSentence() string {
	if m.opts.PurgeProxmoxToken {
		return " The Proxmox API token " + steps.ProxmoxTokenID + " is deleted too."
	}
	return ""
}
