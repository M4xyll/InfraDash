package demo

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/installer/steps"
)

// firstReportDelay is how long the simulated agent takes to report after
// the service starts (realistic pace).
const firstReportDelay = 2400 * time.Millisecond

// agent emulates the infradash-agent CLI (agent-protocol.md §7).
func (r *runner) agent(h handler) (steps.CmdResult, error) {
	switch h.c.Args[0] {
	case "version":
		out, _ := json.Marshal(steps.AgentVersion{Version: AgentVersion, ProtocolVersion: 1, Go: "go1.27.4", OS: "linux", Arch: "amd64"})
		return h.output(30*time.Millisecond, string(out))
	case "status":
		out, _ := json.Marshal(r.status())
		return h.output(60*time.Millisecond, string(out))
	case "enroll":
		return r.enroll(h)
	case "configure":
		// The demo config stays minimal: only the confirmation is simulated.
		return h.output(150*time.Millisecond, r.st.paths.Config+" updated\n")
	}
	return h.fail(2, "unknown command "+h.c.Args[0])
}

func (r *runner) status() steps.AgentStatus {
	st := r.st
	_, err := st.fs.Stat(st.paths.Config)
	s := steps.AgentStatus{Enrolled: err == nil, ServerURL: ServerURL, Version: AgentVersion}
	if !s.Enrolled {
		return s
	}
	s.AgentID, s.AssetID, s.AssetName = "a3f1c2d4-5b6e-4f70-8a9b-0c1d2e3f4a5b", AssetID, Hostname
	st.mu.Lock()
	started, starts := st.started, st.starts
	st.mu.Unlock()
	if started.IsZero() {
		return s
	}
	// FailOnce "verify": the first service start never reaches the server.
	if st.cfg.FailOnce == "verify" && starts == 1 {
		if st.clock.Now().Sub(started) >= firstReportDelay/2 {
			now := st.clock.Now()
			s.LastReportAt, s.LastError = &now, "dial tcp 203.0.113.10:443: connect: connection refused"
		}
		return s
	}
	if st.clock.Now().Sub(started) >= firstReportDelay {
		at := started.Add(firstReportDelay)
		s.LastReportAt, s.LastInventoryAt, s.LastSuccess = &at, &at, true
	}
	return s
}

func (r *runner) enroll(h handler) (steps.CmdResult, error) {
	st := r.st
	lines := []string{
		"collecting host facts (pve-node-01, 32 vCPU, 125.7 GiB RAM)",
		"detected Proxmox VE 8.3.2 and Docker 27.4",
		"enrolling with " + flagValue(h.c.Args, "--server"),
	}
	for _, l := range lines {
		if err := h.sleep(380 * time.Millisecond); err != nil {
			return steps.CmdResult{}, err
		}
		if h.c.OnLine != nil {
			h.c.OnLine(l)
		}
	}
	if st.failNow("enroll") {
		return h.fail(1, "error: server returned 401 invalid_token: invalid enrollment token")
	}
	cfg := "server_url: " + flagValue(h.c.Args, "--server") + "\nagent_id: a3f1c2d4-5b6e-4f70-8a9b-0c1d2e3f4a5b\nagent_token: ida_demo\n"
	if err := st.fs.MkdirAll(st.paths.ConfigDir, 0o700); err != nil {
		return steps.CmdResult{}, err
	}
	if err := st.fs.WriteFileAtomic(st.paths.Config, []byte(cfg), 0o600); err != nil {
		return steps.CmdResult{}, err
	}
	return h.output(300*time.Millisecond, "enrolled as asset "+Hostname+" ("+AssetID[:8]+"…), config written to "+st.paths.Config+"\n")
}

func flagValue(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v
		}
	}
	return ""
}
