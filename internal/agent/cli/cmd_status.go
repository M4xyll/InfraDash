package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/state"
	"github.com/infradash/infradash/internal/agent/version"
)

// cmdStatus implements "infradash-agent status [--config PATH] [--json]". It
// always exits 0: installers poll it while the service starts, and "not
// enrolled yet" or "no report yet" are states, not errors.
func cmdStatus(args []string, env Env) int {
	fset := newFlagSet("status", "[--config PATH] [--json]", env.Stderr)
	path := fset.String("config", config.DefaultPath, "agent configuration file")
	asJSON := fset.Bool("json", false, "print the status as JSON")
	if code := parseFlags(fset, args, env.Stderr); code >= 0 {
		return code
	}

	var notes []string
	enrollment := state.Enrollment{}
	statePath := config.DefaultStateFile
	cfg, _, err := config.Load(*path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		notes = append(notes, fmt.Sprintf("no configuration at %s", *path))
	case err != nil:
		notes = append(notes, err.Error())
	default:
		statePath = cfg.StateFile
		enrollment = state.Enrollment{
			Enrolled: cfg.Enrolled(), AgentID: cfg.AgentID, AssetID: cfg.AssetID, AssetName: cfg.AssetName, ServerURL: cfg.ServerURL,
		}
	}
	st, err := state.Load(statePath)
	if err != nil {
		notes = append(notes, err.Error())
	}
	status := state.BuildStatus(enrollment, st, version.New(env.Version).Version)

	if *asJSON {
		data, _ := json.Marshal(status)
		fmt.Fprintln(env.Stdout, string(data))
		for _, n := range notes {
			fmt.Fprintln(env.Stderr, "note:", n)
		}
		return ExitOK
	}
	printStatus(printer{w: env.Stdout, color: env.useColor(env.Stdout)}, status, notes, time.Now())
	return ExitOK
}

func printStatus(p printer, s state.Status, notes []string, now time.Time) {
	p.heading("InfraDash agent status")
	if !s.Enrolled {
		p.warn("not enrolled: run \"infradash-agent enroll --server URL\" (or the installer)")
	} else {
		name := s.AssetName
		if name == "" {
			name = s.AssetID
		}
		if name == "" {
			name = "agent " + s.AgentID
		}
		p.ok("enrolled as %s", name)
		p.field("server", s.ServerURL)
		p.field("agent id", s.AgentID)
		if s.AssetID != "" {
			p.field("dashboard", s.ServerURL+"/assets/"+s.AssetID)
		}
	}
	switch {
	case s.LastReportAt == nil:
		p.skip("no report yet (is the service running? systemctl status infradash-agent)")
	case s.LastSuccess:
		p.ok("last report %s (%s)", s.LastReportAt.Format(time.RFC3339), ago(now, *s.LastReportAt))
	default:
		p.fail("last report failed %s: %s", ago(now, *s.LastReportAt), s.LastError)
	}
	if s.LastInventoryAt != nil {
		p.field("inventory", fmt.Sprintf("%s (%s)", s.LastInventoryAt.Format(time.RFC3339), ago(now, *s.LastInventoryAt)))
	}
	p.field("version", s.Version)
	for _, n := range notes {
		p.skip("%s", n)
	}
}
