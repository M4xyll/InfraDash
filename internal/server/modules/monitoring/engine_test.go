package monitoring

import "testing"

func TestComputeAssetStatus(t *testing.T) {
	cases := []struct {
		name   string
		in     assetSignals
		status string
		reason string
		ok     bool
	}{
		{"no signal", assetSignals{}, assetUnknown, "no agent, monitor or discovery signal", true},
		{"monitoring disabled wins", assetSignals{MonitoringDisabled: true, Maintenance: true, HasAgent: true, AgentOnline: true, MonitorsDown: 2, MonitorsEnabled: 2}, assetMonitoringOff, "monitoring disabled", true},
		{"maintenance wins", assetSignals{Maintenance: true, HasAgent: true, MonitorsEnabled: 2, MonitorsDown: 2}, assetMaintenance, "maintenance mode", true},
		{"maintenance even when pending", assetSignals{Maintenance: true, HasAgent: true, AgentPending: true}, assetMaintenance, "maintenance mode", true},
		{"agent online", assetSignals{HasAgent: true, AgentOnline: true}, assetUp, "agent online", true},
		{"agent offline", assetSignals{HasAgent: true}, assetDown, "agent offline", true},
		{"agent pending deferred", assetSignals{HasAgent: true, AgentPending: true}, "", "", false},
		{"one monitor up", assetSignals{MonitorsEnabled: 1, MonitorsUp: 1}, assetUp, "monitor up", true},
		{"one monitor down", assetSignals{MonitorsEnabled: 1, MonitorsDown: 1}, assetDown, "monitor down", true},
		{"all monitors up", assetSignals{MonitorsEnabled: 3, MonitorsUp: 3}, assetUp, "3/3 monitors up", true},
		{"all monitors down", assetSignals{MonitorsEnabled: 3, MonitorsDown: 3}, assetDown, "3/3 monitors down", true},
		{"mixed monitors", assetSignals{MonitorsEnabled: 3, MonitorsUp: 1, MonitorsDown: 2}, assetDegraded, "2/3 monitors down", true},
		{"unknown monitors ignored", assetSignals{MonitorsEnabled: 3, MonitorsUp: 2}, assetUp, "2/2 monitors up", true},
		{"only unknown monitors", assetSignals{MonitorsEnabled: 2}, assetUnknown, "waiting for monitor results", true},
		{"agent up monitors down", assetSignals{HasAgent: true, AgentOnline: true, MonitorsEnabled: 2, MonitorsDown: 2}, assetDegraded, "2/2 monitors down", true},
		{"agent down monitors up", assetSignals{HasAgent: true, MonitorsEnabled: 1, MonitorsUp: 1}, assetDegraded, "agent offline", true},
		{"everything down", assetSignals{HasAgent: true, MonitorsEnabled: 2, MonitorsDown: 2}, assetDown, "agent offline, 2/2 monitors down", true},
		{"everything up", assetSignals{HasAgent: true, AgentOnline: true, MonitorsEnabled: 2, MonitorsUp: 2}, assetUp, "agent online, 2/2 monitors up", true},
		{"discovery running", assetSignals{DiscoveredState: "running"}, assetUp, "running", true},
		{"discovery stopped", assetSignals{DiscoveredState: "stopped"}, assetDown, "stopped", true},
		{"discovery exited", assetSignals{DiscoveredState: "exited"}, assetDown, "exited", true},
		{"discovery missing", assetSignals{DiscoveredState: "missing"}, assetDown, "no longer discovered", true},
		{"discovery other ignored", assetSignals{DiscoveredState: "paused"}, assetUnknown, "discovered state: paused", true},
		{"discovery ignored with agent", assetSignals{HasAgent: true, AgentOnline: true, DiscoveredState: "stopped"}, assetUp, "agent online", true},
		{"discovery ignored with monitor", assetSignals{MonitorsEnabled: 1, MonitorsUp: 1, DiscoveredState: "stopped"}, assetUp, "monitor up", true},
		{"discovery ignored with unknown monitor", assetSignals{MonitorsEnabled: 1, DiscoveredState: "running"}, assetUnknown, "waiting for monitor results", true},
	}
	for _, tc := range cases {
		status, reason, ok := computeAssetStatus(tc.in)
		if status != tc.status || reason != tc.reason || ok != tc.ok {
			t.Errorf("%s: got (%q, %q, %v), want (%q, %q, %v)", tc.name, status, reason, ok, tc.status, tc.reason, tc.ok)
		}
	}
}

func TestComputeChanges(t *testing.T) {
	rows := []assetSignalRow{
		{ID: "a", Status: assetUp, Reason: "agent online", Signals: assetSignals{HasAgent: true, AgentOnline: true}},
		{ID: "b", Status: assetUp, Reason: "agent online", Signals: assetSignals{HasAgent: true}},
		{ID: "c", Status: assetUp, Reason: "old reason", Signals: assetSignals{HasAgent: true, AgentOnline: true}},
		{ID: "d", Status: assetUp, Reason: "agent online", Signals: assetSignals{HasAgent: true, AgentPending: true}},
		{ID: "e", Status: assetUnknown, Reason: "", Signals: assetSignals{Maintenance: true}},
	}
	got := computeChanges(rows)
	want := map[string][2]string{
		"b": {assetDown, "agent offline"},
		"c": {assetUp, "agent online"},
		"e": {assetMaintenance, "maintenance mode"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d changes, want %d: %+v", len(got), len(want), got)
	}
	for _, c := range got {
		w, ok := want[c.ID]
		if !ok || c.ToStatus != w[0] || c.Reason != w[1] {
			t.Errorf("unexpected change %+v", c)
		}
	}
}

func TestNextMonitorState(t *testing.T) {
	st := monitorState{Status: statusUnknown, Threshold: 3, Enabled: true}
	steps := []struct {
		ok       bool
		status   string
		failures int
	}{
		{false, statusUnknown, 1},
		{false, statusUnknown, 2},
		{false, statusDown, 3},
		{false, statusDown, 4},
		{true, statusUp, 0},
		{false, statusUp, 1},
		{false, statusUp, 2},
		{true, statusUp, 0},
		{false, statusUp, 1},
		{false, statusUp, 2},
		{false, statusDown, 3},
	}
	for i, s := range steps {
		st = nextMonitorState(st, s.ok)
		if st.Status != s.status || st.Failures != s.failures {
			t.Fatalf("step %d: got %+v, want status %s failures %d", i, st, s.status, s.failures)
		}
	}
	// threshold 1: down at the first failure
	one := nextMonitorState(monitorState{Status: statusUp, Threshold: 1, Enabled: true}, false)
	if one.Status != statusDown {
		t.Fatalf("threshold 1: %+v", one)
	}
	// disabled monitors stay paused and do not count failures
	p := nextMonitorState(monitorState{Status: statusPaused, Failures: 0, Threshold: 1}, false)
	if p.Status != statusPaused || p.Failures != 0 {
		t.Fatalf("paused: %+v", p)
	}
	// counter is capped
	c := nextMonitorState(monitorState{Status: statusDown, Failures: maxConsecutiveFailures, Threshold: 3, Enabled: true}, false)
	if c.Failures != maxConsecutiveFailures {
		t.Fatalf("cap: %+v", c)
	}
}

func TestPauseTransition(t *testing.T) {
	if tr := pauseTransition(true, false, statusUp); tr == nil || tr.from != statusUp || tr.to != statusPaused {
		t.Fatalf("disable: %+v", tr)
	}
	if tr := pauseTransition(false, true, statusPaused); tr == nil || tr.to != statusUnknown {
		t.Fatalf("enable: %+v", tr)
	}
	if tr := pauseTransition(true, true, statusUp); tr != nil {
		t.Fatalf("no toggle: %+v", tr)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("héllo", 2); got != "h" {
		t.Fatalf("rune split: %q", got)
	}
	if got := truncate("abc", 5); got != "abc" {
		t.Fatalf("short: %q", got)
	}
}
