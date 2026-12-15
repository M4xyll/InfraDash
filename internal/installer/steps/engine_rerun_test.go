package steps

import (
	"os"
	"strings"
	"testing"
)

// A --reenroll whose enrollment fails must not delete the Proxmox token the
// running agent still uses (RF-11): the token is only rotated after a
// successful enrollment.
func TestEngineFailedReenrollKeepsProxmoxToken(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatal(err)
	}
	before, _ := h.fs.ReadFile(h.paths.Config)
	h.runner.calls = nil
	opts := h.options()
	opts.Reenroll = true
	opts.Token = "ide_ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ" // stale token
	if _, _, err := h.run(opts); err == nil {
		t.Fatal("expected the enrollment to fail")
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	for _, forbidden := range []string{"pveum user token remove", "pveum user token add", "configure", "systemctl stop"} {
		if strings.Contains(cmds, forbidden) {
			t.Errorf("failed re-enrollment ran %q:\n%s", forbidden, cmds)
		}
	}
	if !h.runner.tokenSet {
		t.Error("the Proxmox token was deleted")
	}
	if after, _ := h.fs.ReadFile(h.paths.Config); string(after) != string(before) {
		t.Error("the running agent's config was modified")
	}
}

func TestEngineReenrollRotatesTokenAfterEnrolling(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatal(err)
	}
	h.runner.calls = nil
	opts := h.options()
	opts.Reenroll = true
	if _, _, err := h.run(opts); err != nil {
		t.Fatalf("reenroll: %v (hint: %s)", err, HintOf(err))
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	enroll, remove := strings.Index(cmds, "infradash-agent enroll"), strings.Index(cmds, "pveum user token remove infradash@pve agent")
	if enroll < 0 || remove < 0 || remove < enroll {
		t.Fatalf("token must be rotated after the enrollment:\n%s", cmds)
	}
	if cfg := h.agentConfig(); cfg.Collectors.Proxmox != "true" || cfg.Proxmox.TokenSecret != testProxmoxValue {
		t.Errorf("new token not configured: %+v", cfg.Proxmox)
	}
}

// A re-run with another --docker choice reaches agent.yaml, not only the
// group membership and the unit (RF-12).
func TestEngineRerunAppliesDockerChoice(t *testing.T) {
	h := newTestHost(t, hostOptions{docker: true, root: true})
	opts := h.options()
	opts.Docker = ChoiceNo
	if _, _, err := h.run(opts); err != nil {
		t.Fatal(err)
	}
	if h.agentConfig().Collectors.Docker {
		t.Fatal("docker enabled although declined")
	}

	opts.Token, opts.Docker = "", ChoiceYes
	if _, res, err := h.run(opts); err != nil || !res.DockerAccess {
		t.Fatalf("grant: %v %+v", err, res)
	}
	if !h.agentConfig().Collectors.Docker {
		t.Fatal("re-run with --docker yes left collectors.docker false")
	}
	if !strings.Contains(strings.Join(h.runner.commandLines(), "\n"), "configure --config /etc/infradash-agent/agent.yaml --docker=true") {
		t.Errorf("configure not run:\n%s", strings.Join(h.runner.commandLines(), "\n"))
	}

	opts.Docker = ChoiceNo
	if _, _, err := h.run(opts); err != nil {
		t.Fatal(err)
	}
	if h.agentConfig().Collectors.Docker {
		t.Fatal("re-run with --docker no left collectors.docker true")
	}
}

// --proxmox on re-runs: auto keeps an earlier "no", yes creates the token
// that was never created, no disables the collector (RF-12).
func TestEngineRerunProxmoxChoices(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	opts := h.options()
	opts.Proxmox = ChoiceNo
	if _, _, err := h.run(opts); err != nil {
		t.Fatal(err)
	}
	if cfg := h.agentConfig(); cfg.Collectors.Proxmox != "false" || h.runner.tokenSet {
		t.Fatalf("proxmox not disabled: %+v token=%t", cfg.Collectors, h.runner.tokenSet)
	}

	h.runner.calls = nil
	opts.Token, opts.Proxmox = "", ChoiceAuto
	if _, _, err := h.run(opts); err != nil {
		t.Fatal(err)
	}
	if cmds := strings.Join(h.runner.commandLines(), "\n"); strings.Contains(cmds, "pveum") || strings.Contains(cmds, "configure") {
		t.Fatalf("--proxmox auto overrode an earlier no:\n%s", cmds)
	}

	opts.Proxmox = ChoiceYes
	_, res, err := h.run(opts)
	if err != nil {
		t.Fatalf("enable: %v (hint: %s)", err, HintOf(err))
	}
	cfg := h.agentConfig()
	if !res.Proxmox || cfg.Collectors.Proxmox != "true" || cfg.Proxmox.TokenSecret != testProxmoxValue || cfg.Proxmox.Fingerprint == "" {
		t.Fatalf("re-run with --proxmox yes did not configure the token: %+v %+v", cfg.Collectors, res)
	}

	opts.Proxmox = ChoiceNo
	if _, _, err := h.run(opts); err != nil {
		t.Fatal(err)
	}
	if cfg := h.agentConfig(); cfg.Collectors.Proxmox != "false" {
		t.Fatalf("re-run with --proxmox no left %q", cfg.Collectors.Proxmox)
	}
}

// pveproxy serves pveproxy-ssl.pem (ACME/custom) when it exists: that is
// the certificate to pin, and a re-run re-pins a renewed one without
// rotating the token (RF-09).
func TestEnginePinsServedCertificate(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	acme := selfSignedPEM(t)
	if err := os.WriteFile(h.fs.path(h.paths.PVEProxyCert), acme, 0o640); err != nil {
		t.Fatal(err)
	}
	want, _ := CertFingerprintPEM(acme)
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatal(err)
	}
	if got := h.agentConfig().Proxmox.Fingerprint; got != want {
		t.Fatalf("pinned %s, want the served pveproxy-ssl.pem %s", got, want)
	}

	renewed := selfSignedPEM(t)
	if err := os.WriteFile(h.fs.path(h.paths.PVEProxyCert), renewed, 0o640); err != nil {
		t.Fatal(err)
	}
	want, _ = CertFingerprintPEM(renewed)
	h.runner.calls = nil
	opts := h.options()
	opts.Token = ""
	if _, _, err := h.run(opts); err != nil {
		t.Fatalf("re-run: %v", err)
	}
	if got := h.agentConfig().Proxmox.Fingerprint; got != want {
		t.Fatalf("re-run kept %s, want the renewed certificate %s", got, want)
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	if strings.Contains(cmds, "pveum user token add") || !strings.Contains(cmds, "configure --config /etc/infradash-agent/agent.yaml --proxmox-fingerprint ") {
		t.Errorf("re-pin should only update the fingerprint:\n%s", cmds)
	}
}

// A kept configuration whose token was deleted in Proxmox gets a new one.
func TestEngineRecreatesDeletedToken(t *testing.T) {
	h := newTestHost(t, hostOptions{proxmox: true, root: true})
	if _, _, err := h.run(h.options()); err != nil {
		t.Fatal(err)
	}
	h.runner.tokenSet = false // removed by an admin
	h.runner.calls = nil
	opts := h.options()
	opts.Token = ""
	if _, _, err := h.run(opts); err != nil {
		t.Fatal(err)
	}
	cmds := strings.Join(h.runner.commandLines(), "\n")
	if !strings.Contains(cmds, "pveum user token add") || !strings.Contains(cmds, "--proxmox-token-id infradash@pve!agent") {
		t.Fatalf("deleted token not re-created:\n%s", cmds)
	}
}
