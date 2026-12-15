package steps

import (
	"slices"
	"testing"
)

func TestParseAgentSettings(t *testing.T) {
	s, err := ParseAgentSettings([]byte(`
server_url: https://x
collectors:
  docker: false
  proxmox: true
proxmox:
  url: https://127.0.0.1:8006/
  token_id: infradash@pve!agent
  token_secret: s3cr3t
  fingerprint_sha256: AB:CD
`))
	if err != nil {
		t.Fatal(err)
	}
	want := AgentSettings{Docker: false, Proxmox: "true", ProxmoxURL: "https://127.0.0.1:8006/", ProxmoxTokenID: "infradash@pve!agent", ProxmoxToken: true, ProxmoxFingerprint: "AB:CD"}
	if s != want {
		t.Fatalf("got %+v, want %+v", s, want)
	}
	if !s.LocalProxmoxURL() {
		t.Error("trailing slash should still be the local API")
	}

	// Absent keys take the agent's defaults; a token id alone is no token.
	s, err = ParseAgentSettings([]byte("server_url: https://x\nproxmox:\n  token_id: a@pve!b\n"))
	if err != nil || !s.Docker || s.Proxmox != "auto" || s.ProxmoxToken || s.ProxmoxURL != ProxmoxLocalURL {
		t.Fatalf("defaults: %+v, %v", s, err)
	}
	if _, err := ParseAgentSettings([]byte("collectors: [")); err == nil {
		t.Fatal("expected a YAML error")
	}
	for in, want := range map[string]string{"false": "false", "no": "false", "on": "true", "auto": "auto", "": "auto"} {
		if got := normalizeProxmoxMode(in); got != want {
			t.Errorf("normalizeProxmoxMode(%q) = %q", in, got)
		}
	}
}

func TestSettingsArgs(t *testing.T) {
	local := AgentSettings{Docker: true, Proxmox: "true", ProxmoxURL: ProxmoxLocalURL, ProxmoxTokenID: ProxmoxTokenID, ProxmoxToken: true, ProxmoxFingerprint: "ab:cd"}
	cases := []struct {
		name string
		cur  AgentSettings
		ctx  Context
		want []string
	}{
		{"converged", local, Context{DockerGranted: true, ProxmoxToken: &ProxmoxToken{ID: ProxmoxTokenID, Fingerprint: "AB:CD"}}, nil},
		{"docker revoked", local, Context{ProxmoxToken: &ProxmoxToken{ID: ProxmoxTokenID, Fingerprint: "AB:CD"}}, []string{"--docker=false"}},
		{"re-pin only", local, Context{DockerGranted: true, ProxmoxToken: &ProxmoxToken{ID: ProxmoxTokenID, Fingerprint: "EF:01"}},
			[]string{"--proxmox-fingerprint", "EF:01"}},
		{"new token", AgentSettings{Docker: true, Proxmox: "auto", ProxmoxURL: "https://10.0.0.1:8006"},
			Context{DockerGranted: true, ProxmoxToken: &ProxmoxToken{ID: ProxmoxTokenID, Secret: "x", Fingerprint: "AB:CD"}},
			[]string{"--proxmox=true", "--proxmox-url", ProxmoxLocalURL, "--proxmox-token-id", ProxmoxTokenID, "--proxmox-fingerprint", "AB:CD"}},
		{"custom endpoint kept", AgentSettings{Docker: true, Proxmox: "true", ProxmoxURL: "https://pve.lan:8006", ProxmoxToken: true},
			Context{DockerGranted: true, ProxmoxToken: &ProxmoxToken{Custom: true}}, nil},
		{"explicit no", local, Context{DockerGranted: true, Options: Options{Proxmox: ChoiceNo}}, []string{"--proxmox=false"}},
		{"auto leaves it", local, Context{DockerGranted: true, Options: Options{Proxmox: ChoiceAuto}}, nil},
	}
	for _, c := range cases {
		if got := SettingsArgs(c.cur, &c.ctx); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSettingsSummary(t *testing.T) {
	got := settingsSummary([]string{"--docker=true", "--proxmox=true", "--proxmox-token-id", "id", "--proxmox-fingerprint", "ab"})
	if got != "Docker true, Proxmox true, Proxmox token, certificate pin" {
		t.Fatalf("got %q", got)
	}
}
