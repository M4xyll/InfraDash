package plain

import (
	"strings"

	"github.com/infradash/infradash/internal/installer/format"
	"github.com/infradash/infradash/internal/installer/session"
	"github.com/infradash/infradash/internal/installer/steps"
)

// Header prints the banner and the host overview.
func (r *Renderer) Header(sess *session.Session) {
	title := "InfraDash agent installer " + format.Version(sess.Version)
	if sess.Demo {
		title += r.st.yellow("  [demo: simulated host, no changes are made]")
	}
	r.Printf("%s %s", r.st.accent("◆"), r.st.bold(title))
	r.Printf("")
}

// Checks prints the system checks.
func (r *Renderer) Checks(checks []steps.Check) {
	width := 0
	for _, c := range checks {
		width = max(width, len(c.Label))
	}
	for _, c := range checks {
		label := c.Label + strings.Repeat(" ", width-len(c.Label))
		mark := r.st.green(markOK)
		switch c.Status {
		case steps.CheckWarn:
			mark = r.st.yellow(markWarn)
		case steps.CheckFail:
			mark = r.st.red(markFail)
		case steps.CheckInfo:
			mark = r.st.dim(markInfo)
		}
		r.Printf("  %s %s  %s", mark, label, r.st.dim(c.Detail))
		if c.Hint != "" && c.Status != steps.CheckOK {
			r.Printf("    %s", r.st.dim(c.Hint))
		}
	}
	r.Printf("")
}

// Summary prints the final success block.
func (r *Renderer) Summary(res *steps.Result, warnings []string) {
	r.Printf("")
	if res.Mode != steps.ModeInstall {
		r.Printf("%s %s", r.st.green(markOK), r.st.bold(uninstallTitle(res.Mode)))
		if res.ServerURL != "" {
			r.Printf("  Revoke the agent in the dashboard: %s", r.st.cyan(strings.TrimRight(res.ServerURL, "/")+"/agents"))
		}
		return
	}
	title := "InfraDash agent installed and reporting"
	if res.KeptEnroll {
		title = "InfraDash agent upgraded and reporting"
	}
	r.Printf("%s %s", r.st.green(markOK), r.st.bold(title))
	for _, kv := range SummaryRows(res) {
		r.Printf("  %-10s %s", kv[0], kv[1])
	}
	for _, w := range warnings {
		r.Printf("  %s %s", r.st.yellow(markWarn), w)
	}
}

// Failure prints the error, its hint and where to find the log.
func (r *Renderer) Failure(err error, logPath string) {
	r.Printf("")
	r.Printf("%s %s", r.st.red(markFail), r.st.bold(r.st.red("Installation failed: "+err.Error())))
	if hint := steps.HintOf(err); hint != "" {
		r.Printf("  %s %s", r.st.bold("hint:"), hint)
	}
	if logPath != "" {
		r.Printf("  %s  %s", r.st.bold("log:"), logPath)
	}
	r.Printf("  It is safe to re-run the installer once the problem is fixed.")
}

func uninstallTitle(m steps.Mode) string {
	if m == steps.ModePurgeToken {
		return "Proxmox API token removed"
	}
	return "InfraDash agent removed"
}

// SummaryRows returns the key/value lines of a successful install.
func SummaryRows(res *steps.Result) [][2]string {
	rows := [][2]string{
		{"Asset", res.AssetName},
		{"Server", res.ServerURL},
		{"Agent", format.Version(res.AgentVersion)},
	}
	if res.DashboardURL != "" {
		rows = append(rows, [2]string{"Dashboard", res.DashboardURL})
	}
	var extras []string
	if res.DockerAccess {
		extras = append(extras, "Docker")
	}
	if res.Proxmox {
		extras = append(extras, "Proxmox VE")
	}
	if len(extras) > 0 {
		rows = append(rows, [2]string{"Collects", strings.Join(extras, " + ") + " inventory"})
	}
	return rows
}
