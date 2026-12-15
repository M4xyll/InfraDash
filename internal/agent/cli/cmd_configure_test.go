package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/enroll"
)

const (
	testPVESecret = "5f0b9d0c-1f2e-4a5b-9c7d-0123456789ab"
	testPVEPin    = "ab:cd:ef:01:23:45:67:89:ab:cd:ef:01:23:45:67:89:ab:cd:ef:01:23:45:67:89:ab:cd:ef:01:23:45:67:89"
)

func configureJSON(t *testing.T, vars map[string]string, args ...string) configuredSettings {
	t.Helper()
	code, out, errOut := runCLI(t, vars, append([]string{"configure", "--json"}, args...)...)
	if code != ExitOK {
		t.Fatalf("configure %v: exit %d: %s", args, code, errOut)
	}
	var s configuredSettings
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("configure output %q: %v", out, err)
	}
	return s
}

// Installers re-running without --reenroll must be able to change the
// collector toggles (RF-12) and rotate/re-pin the Proxmox token (RF-09,
// RF-11) without a new enrollment.
func TestConfigureUpdatesSettings(t *testing.T) {
	path, _ := writeConfig(t, "http://127.0.0.1:9")
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}

	// No flags: print only.
	s := configureJSON(t, nil, "--config", path)
	if len(s.Changed) != 0 || s.Docker || s.Proxmox != "false" || s.ProxmoxToken {
		t.Fatalf("unexpected initial settings %+v", s)
	}

	vars := map[string]string{enroll.EnvProxmoxTokenSecret: testPVESecret}
	s = configureJSON(t, vars, "--config", path, "--docker=true", "--proxmox=true",
		"--proxmox-url", "https://127.0.0.1:8006", "--proxmox-token-id", "infradash@pve!agent",
		"--proxmox-fingerprint", testPVEPin)
	if !s.Docker || s.Proxmox != "true" || !s.ProxmoxToken || s.ProxmoxFingerprint != testPVEPin || len(s.Changed) != 5 {
		t.Fatalf("settings not applied: %+v", s)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), testPVESecret) {
		t.Fatal("secret not stored in the config")
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640 kept", info.Mode().Perm())
	}
	cfg, _, err := config.Load(path)
	if err != nil || cfg.ValidateEnrolled() != nil || cfg.AgentToken != testAgentToken {
		t.Fatalf("config damaged: %v", err)
	}

	// Same flags again: unchanged, nothing written. Docker off only flips docker.
	if s = configureJSON(t, vars, "--config", path, "--docker=true", "--proxmox=true"); len(s.Changed) != 0 {
		t.Fatalf("idempotent run changed %v", s.Changed)
	}
	if s = configureJSON(t, nil, "--config", path, "--docker=false"); s.Docker || len(s.Changed) != 1 || !s.ProxmoxToken {
		t.Fatalf("docker off: %+v", s)
	}

	// Human output never shows the secret.
	code, out, _ := runCLI(t, nil, "configure", "--config", path)
	if code != ExitOK || strings.Contains(out, testPVESecret) || !strings.Contains(out, "unchanged") {
		t.Fatalf("human output (exit %d):\n%s", code, out)
	}
}

func TestConfigureErrors(t *testing.T) {
	path, _ := writeConfig(t, "http://127.0.0.1:9")
	before, _ := os.ReadFile(path)

	// A token id without its secret is a usage error.
	if code, _, errOut := runCLI(t, nil, "configure", "--config", path, "--proxmox-token-id", "infradash@pve!agent"); code != ExitUsage ||
		!strings.Contains(errOut, enroll.EnvProxmoxTokenSecret) {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	// Proxmox forced on without a token is refused; the file is untouched.
	if code, _, errOut := runCLI(t, nil, "configure", "--config", path, "--proxmox=true"); code != ExitFailure ||
		!strings.Contains(errOut, "token_id and token_secret") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatal("refused update modified the file")
	}
	// Missing file.
	if code, _, _ := runCLI(t, nil, "configure", "--config", filepath.Join(t.TempDir(), "none.yaml")); code != ExitFailure {
		t.Fatalf("missing config: exit %d", code)
	}
	if code, _, _ := runCLI(t, nil, "configure", "--config", path, "--proxmox=maybe"); code != ExitUsage {
		t.Fatalf("invalid mode: exit %d", code)
	}
}
