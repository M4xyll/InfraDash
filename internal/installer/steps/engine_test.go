package steps

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestEngineHappyPath(t *testing.T) {
	h := newTestHost(t, hostOptions{docker: true, proxmox: true, root: true})
	events, res, err := h.run(h.options())
	if err != nil {
		t.Fatalf("run: %v (hint: %s)", err, HintOf(err))
	}

	// Binary installed atomically with the published content.
	got, err := h.fs.ReadFile(h.paths.Binary)
	if err != nil || string(got) != string(h.binary) {
		t.Fatalf("binary not installed correctly: %v", err)
	}
	if m := h.fileMode(h.paths.Binary); m != 0o755 {
		t.Errorf("binary mode = %o, want 755", m)
	}
	if o := h.fs.chowns[h.paths.Binary]; o != [2]int{0, 0} {
		t.Errorf("binary owner = %v, want root", o)
	}

	// Config ownership root:infradash-agent 0640, dirs 0750.
	if m := h.fileMode(h.paths.Config); m != 0o640 {
		t.Errorf("config mode = %o, want 640", m)
	}
	if o := h.fs.chowns[h.paths.Config]; o != [2]int{0, 990} {
		t.Errorf("config owner = %v, want 0:990", o)
	}
	if m := h.fileMode(h.paths.ConfigDir); m != 0o750 {
		t.Errorf("config dir mode = %o, want 750", m)
	}
	if o := h.fs.chowns[h.paths.ConfigDir]; o != [2]int{0, 990} {
		t.Errorf("config dir owner = %v, want 0:990", o)
	}

	// Unit with Docker supplementary group.
	unit, _ := h.fs.ReadFile(h.paths.Unit)
	if !strings.Contains(string(unit), "\nSupplementaryGroups=docker\n") {
		t.Errorf("unit lacks docker group:\n%s", unit)
	}

	cmds := strings.Join(h.runner.commandLines(), "\n")
	for _, want := range []string{
		"groupadd --system infradash-agent",
		"useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin --gid infradash-agent",
		"usermod -aG docker infradash-agent",
		"pveum user add infradash@pve --comment InfraDash agent (read-only)",
		"pveum aclmod / -user infradash@pve -role PVEAuditor",
		"pveum user token add infradash@pve agent --privsep 0 --output-format json",
		"infradash-agent enroll --server " + h.server.URL + " --config /etc/infradash-agent/agent.yaml --docker=true --proxmox=auto",
		"infradash-agent configure --config /etc/infradash-agent/agent.yaml --proxmox=true --proxmox-token-id infradash@pve!agent --proxmox-fingerprint ",
		"systemctl daemon-reload",
		"systemctl enable --now infradash-agent.service",
	} {
		if !strings.Contains(cmds, want) {
			t.Errorf("missing command %q in:\n%s", want, cmds)
		}
	}
	if strings.Contains(cmds, "pveum user token remove") {
		t.Error("token removed although it did not exist")
	}
	if strings.Index(cmds, "infradash-agent enroll") > strings.Index(cmds, "pveum user token add") {
		t.Errorf("Proxmox token created before the enrollment:\n%s", cmds)
	}
	cfg := h.agentConfig()
	if !cfg.Collectors.Docker || cfg.Collectors.Proxmox != "true" || cfg.Proxmox.TokenID != ProxmoxTokenID ||
		cfg.Proxmox.TokenSecret != testProxmoxValue || cfg.Proxmox.Fingerprint == "" {
		t.Errorf("agent settings not written: %+v", cfg.Collectors)
	}

	// Result and event stream.
	if res.AssetID != testAssetID || res.DashboardURL != h.server.URL+"/assets/"+testAssetID {
		t.Errorf("unexpected result: %+v", res)
	}
	if !res.Enrolled || !res.DockerAccess || !res.Proxmox || res.AgentVersion != "1.4.2" {
		t.Errorf("unexpected result flags: %+v", res)
	}
	if _, ok := events[0].(PlanReady); !ok {
		t.Errorf("first event = %T, want PlanReady", events[0])
	}
	if fin, ok := events[len(events)-1].(RunFinished); !ok || fin.Err != nil {
		t.Errorf("last event = %#v, want successful RunFinished", events[len(events)-1])
	}
	assertNoSecrets(t, h, events)
	assertNoDownloadLeftovers(t, h)
}

func TestEngineChecksumMismatchAborts(t *testing.T) {
	h := newTestHost(t, hostOptions{root: true})
	h.served = append([]byte("tampered"), h.binary...)
	events, _, err := h.run(h.options())
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch, got %v", err)
	}
	if HintOf(err) == "" {
		t.Error("checksum failure has no hint")
	}
	if _, statErr := h.fs.Stat(h.paths.Binary); statErr == nil {
		t.Error("binary installed despite checksum mismatch")
	}
	var failed *StepFailed
	for _, e := range events {
		if f, ok := e.(StepFailed); ok {
			failed = &f
		}
		if s, ok := e.(StepStarted); ok && s.Step.ID == StepInstallBinary {
			t.Error("install step started after mismatch")
		}
	}
	if failed == nil || failed.ID != StepDownload {
		t.Fatalf("expected download step failure, got %+v", failed)
	}
	if len(h.runner.commandLines()) != 0 {
		t.Errorf("commands ran after mismatch: %v", h.runner.commandLines())
	}
	assertNoDownloadLeftovers(t, h)
}

func TestEngineIdempotentRerun(t *testing.T) {
	h := newTestHost(t, hostOptions{docker: true, proxmox: true, root: true})
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatalf("first run: %v", err)
	}
	h.runner.calls = nil
	opts := h.options()
	opts.Token = "" // not needed: the enrollment is kept
	events, res, err := h.run(opts)
	if err != nil {
		t.Fatalf("second run: %v (hint: %s)", err, HintOf(err))
	}
	tr := NewTracker(0)
	for _, e := range events {
		tr.Apply(e)
	}
	for id, want := range map[StepID]StepState{
		StepInstallBinary: StateSkipped,
		StepProxmox:       StateDone, // token kept, certificate re-pinned
		StepEnroll:        StateSkipped,
		StepSettings:      StateDone,
		StepService:       StateDone,
		StepVerify:        StateDone,
	} {
		if s, _ := tr.Step(id); s.State != want {
			t.Errorf("step %s state = %v, want %v", id, s.State, want)
		}
	}
	if s, _ := tr.Step(StepDownload); s.Message != "already up to date" {
		t.Errorf("download message = %q", s.Message)
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	for _, forbidden := range []string{"enroll", "pveum user token add", "pveum user token remove", "useradd", "usermod", "configure"} {
		if strings.Contains(cmds, forbidden) {
			t.Errorf("re-run executed %q:\n%s", forbidden, cmds)
		}
	}
	if !strings.Contains(cmds, "systemctl stop infradash-agent.service") {
		t.Errorf("running service not restarted:\n%s", cmds)
	}
	if !res.KeptEnroll || res.Enrolled {
		t.Errorf("result should report a kept enrollment: %+v", res)
	}
}

func TestEngineReenrollForcesAndRecreatesToken(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatal(err)
	}
	h.runner.calls = nil
	opts := h.options()
	opts.Reenroll = true
	if _, _, err := h.run(opts); err != nil {
		t.Fatalf("reenroll: %v", err)
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	if !strings.Contains(cmds, "pveum user token remove infradash@pve agent") {
		t.Errorf("existing token not re-created:\n%s", cmds)
	}
	if !strings.Contains(cmds, " --force") {
		t.Errorf("enroll without --force:\n%s", cmds)
	}
}

func TestEngineDockerDeclinedRevokesMembership(t *testing.T) {
	h := newTestHost(t, hostOptions{docker: true, root: true})
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatal(err)
	}
	h.runner.calls = nil
	opts := h.options()
	opts.Docker = ChoiceNo
	if _, _, err := h.run(opts); err != nil {
		t.Fatal(err)
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	if !strings.Contains(cmds, "gpasswd -d infradash-agent docker") {
		t.Errorf("docker membership not revoked:\n%s", cmds)
	}
	unit, _ := h.fs.ReadFile(h.paths.Unit)
	if !strings.Contains(string(unit), "\nSupplementaryGroups=\n") {
		t.Errorf("unit still grants docker:\n%s", unit)
	}
}

func TestEngineRequiresRoot(t *testing.T) {
	h := newTestHost(t, hostOptions{root: false})
	_, _, err := h.run(h.options())
	if err == nil || !strings.Contains(err.Error(), "Administrator privileges") {
		t.Fatalf("expected root failure, got %v", err)
	}
	if !strings.Contains(HintOf(err), "sudo") {
		t.Errorf("hint = %q", HintOf(err))
	}
}

func TestEngineEnrollFailureHint(t *testing.T) {
	h := newTestHost(t, hostOptions{root: true})
	opts := h.options()
	opts.Token = "ide_ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ"
	_, _, err := h.run(opts)
	if err == nil || !strings.Contains(HintOf(err), "Agents → Add agent") {
		t.Fatalf("expected invalid token hint, got %v / %q", err, HintOf(err))
	}
}

func TestEngineValidation(t *testing.T) {
	h := newTestHost(t, hostOptions{root: true})
	opts := h.options()
	opts.Token = ""
	_, err := NewEngine(context.Background(), Config{Options: opts, System: h.sys})
	fes := FieldErrors(err)
	if len(fes) != 1 || fes[0].Field != "token" {
		t.Fatalf("expected token field error, got %v", err)
	}
	opts = h.options()
	opts.InsecureHTTP = false
	_, err = NewEngine(context.Background(), Config{Options: opts, System: h.sys})
	if fes := FieldErrors(err); len(fes) != 1 || fes[0].Field != "server" {
		t.Fatalf("expected server field error for plain http, got %v", err)
	}
}

func TestEngineCancelled(t *testing.T) {
	h := newTestHost(t, hostOptions{root: true})
	eng, err := NewEngine(context.Background(), Config{Options: h.options(), System: h.sys})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = eng.Run(ctx)
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("expected ErrCancelled, got %v", err)
	}
}

func TestEngineUninstall(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatal(err)
	}
	h.runner.calls = nil
	_, res, err := h.run(Options{Uninstall: true, PurgeProxmoxToken: true})
	if err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	for _, p := range []string{h.paths.Binary, h.paths.Unit, h.paths.ConfigDir, h.paths.StateDir} {
		if _, err := h.fs.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still exists", p)
		}
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	for _, want := range []string{
		"systemctl disable --now infradash-agent.service",
		"userdel infradash-agent",
		"pveum user token remove infradash@pve agent",
	} {
		if !strings.Contains(cmds, want) {
			t.Errorf("missing %q in:\n%s", want, cmds)
		}
	}
	if res.Mode != ModeUninstall {
		t.Errorf("mode = %v", res.Mode)
	}
}

func TestEnginePurgeTokenOnly(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	_, _, err := h.run(Options{PurgeProxmoxToken: true})
	if err != nil {
		t.Fatal(err)
	}
	cmds := h.runner.commandLines()
	found := false
	for _, c := range cmds {
		if strings.HasPrefix(c, "pveum user token remove") {
			found = true
		}
		if strings.HasPrefix(c, "userdel") || strings.HasPrefix(c, "systemctl disable") {
			t.Errorf("purge-only flow ran %q", c)
		}
	}
	if !found {
		t.Errorf("token not removed: %v", cmds)
	}
}

func assertNoSecrets(t *testing.T, h *testHost, events []Event) {
	t.Helper()
	secrets := []string{testToken, testProxmoxValue, "ida_secretsecretsecret"}
	h.runner.mu.Lock()
	defer h.runner.mu.Unlock()
	for _, c := range h.runner.calls {
		argv := strings.Join(c.Args, " ")
		for _, s := range secrets {
			if strings.Contains(argv, s) {
				t.Errorf("secret leaked in argv: %s %s", c.Path, argv)
			}
		}
	}
	for _, e := range events {
		var text string
		switch ev := e.(type) {
		case StepLog:
			text = ev.Line
		case StepProgress:
			text = ev.Message
		case StepDone:
			text = ev.Message
		case StepWarning:
			text = ev.Message
		}
		for _, s := range secrets {
			if strings.Contains(text, s) {
				t.Errorf("secret leaked in event %T: %q", e, text)
			}
		}
	}
}

func assertNoDownloadLeftovers(t *testing.T, h *testHost) {
	t.Helper()
	entries, err := os.ReadDir(h.fs.path("/usr/local/bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".download-") {
			t.Errorf("temporary download left behind: %s", e.Name())
		}
	}
}
