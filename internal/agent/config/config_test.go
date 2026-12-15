package config

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testAgentID     = "3f1c2b4a-1111-4222-8333-444455556666"
	testAgentToken  = "ida_0123456789abcdefghijABCDEFGHIJ0123456789"
	testProxmoxPin  = "AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89"
	testPVESecret   = "8a1c3d2e-aaaa-bbbb-cccc-0123456789ab"
	testEnrollToken = "ide_0123456789abcdefghijABCDEFGHIJ0123456789"
)

const fullYAML = `
server_url: https://dash.example.com
agent_id: ` + testAgentID + `
agent_token: ` + testAgentToken + `
tls:
  fingerprint_sha256: ""
  insecure_http: false
collectors:
  docker: true
  docker_socket: /var/run/docker.sock
  proxmox: auto
proxmox:
  url: https://127.0.0.1:8006
  token_id: infradash@pve!agent
  token_secret: ` + testPVESecret + `
  fingerprint_sha256: ` + testProxmoxPin + `
log_level: info
state_file: /var/lib/infradash-agent/state.json
`

func validConfig() *Config {
	c := Default()
	c.ServerURL = "https://dash.example.com"
	c.AgentID = testAgentID
	c.AgentToken = testAgentToken
	return c
}

func TestParseFullDocument(t *testing.T) {
	c, err := Parse([]byte(fullYAML))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := c.ValidateEnrolled(); err != nil {
		t.Fatalf("ValidateEnrolled: %v", err)
	}
	if !c.Enrolled() || !c.ProxmoxTokenConfigured() || c.Collectors.Proxmox != ProxmoxAuto || !c.Collectors.Docker {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestParseAppliesDefaults(t *testing.T) {
	c, err := Parse([]byte("server_url: https://dash.example.com\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Collectors.Docker || c.Collectors.DockerSocket != DefaultDockerSocket || c.Collectors.Proxmox != ProxmoxAuto ||
		c.Proxmox.URL != DefaultProxmoxURL || c.LogLevel != "info" || c.StateFile != DefaultStateFile {
		t.Fatalf("defaults not applied: %+v", c)
	}
	if c.Enrolled() {
		t.Fatal("a config without credentials must not be enrolled")
	}
	if err := c.ValidateEnrolled(); !errors.Is(err, ErrNotEnrolled) {
		t.Fatalf("ValidateEnrolled = %v, want ErrNotEnrolled", err)
	}
}

func TestParseRejectsUnknownAndEmpty(t *testing.T) {
	if _, err := Parse([]byte("server_url: https://a\ntls:\n  insecure_htttp: true\n")); err == nil {
		t.Fatal("unknown key accepted")
	}
	if _, err := Parse([]byte("  \n")); err == nil {
		t.Fatal("empty file accepted")
	}
}

func TestParseMasksQuotedValues(t *testing.T) {
	_, err := Parse([]byte("server_url: https://a\ntls:\n  insecure_http: " + testAgentToken + "\n"))
	if err == nil {
		t.Fatal("type error not reported")
	}
	if strings.Contains(err.Error(), testAgentToken) {
		t.Fatalf("error leaks the value: %v", err)
	}
}

func TestProxmoxModeYAML(t *testing.T) {
	for in, want := range map[string]ProxmoxMode{"true": ProxmoxOn, "false": ProxmoxOff, "auto": ProxmoxAuto, `"true"`: ProxmoxOn} {
		c, err := Parse([]byte("server_url: https://a\ncollectors:\n  proxmox: " + in + "\n"))
		if err != nil || c.Collectors.Proxmox != want {
			t.Errorf("proxmox: %s => %v, %v; want %v", in, c, err, want)
		}
	}
	if _, err := Parse([]byte("server_url: https://a\ncollectors:\n  proxmox: maybe\n")); err == nil {
		t.Error("invalid mode accepted")
	}
	c := validConfig()
	c.Collectors.Proxmox = ProxmoxOff
	data, err := c.Marshal()
	if err != nil || !strings.Contains(string(data), "proxmox: false") {
		t.Fatalf("marshal = %s, %v", data, err)
	}
}

func TestValidateErrors(t *testing.T) {
	tests := map[string]struct {
		mutate func(*Config)
		want   string
	}{
		"missing server": {func(c *Config) { c.ServerURL = "" }, "server_url"},
		"plain http":     {func(c *Config) { c.ServerURL = "http://dash" }, "plain http"},
		"http + pin": {func(c *Config) {
			c.ServerURL = "http://dash"
			c.TLS.InsecureHTTP = true
			c.TLS.FingerprintSHA256 = testProxmoxPin
		}, "fingerprint"},
		"bad pin":           {func(c *Config) { c.TLS.FingerprintSHA256 = "abcd" }, "tls.fingerprint_sha256"},
		"token without id":  {func(c *Config) { c.AgentID = "" }, "both must be set"},
		"bad agent id":      {func(c *Config) { c.AgentID = "not-a-uuid" }, "UUID"},
		"bad token prefix":  {func(c *Config) { c.AgentToken = testEnrollToken }, `"ida_"`},
		"bad token chars":   {func(c *Config) { c.AgentToken = "ida_" + strings.Repeat("!", 40) }, "invalid characters"},
		"relative socket":   {func(c *Config) { c.Collectors.DockerSocket = "docker.sock" }, "docker_socket"},
		"bad log level":     {func(c *Config) { c.LogLevel = "loud" }, "log_level"},
		"relative state":    {func(c *Config) { c.StateFile = "state.json" }, "state_file"},
		"proxmox on no tok": {func(c *Config) { c.Collectors.Proxmox = ProxmoxOn }, "token_id and token_secret"},
		"proxmox secret":    {func(c *Config) { c.Proxmox.TokenID = "infradash@pve!agent" }, "token_id and token_secret"},
		"proxmox bad tokid": {func(c *Config) { c.Proxmox.TokenID = "nope"; c.Proxmox.TokenSecret = testPVESecret }, "user@realm!tokenname"},
		"proxmox remote http": {func(c *Config) {
			c.Proxmox.TokenID, c.Proxmox.TokenSecret, c.Proxmox.URL = "infradash@pve!agent", testPVESecret, "http://10.0.0.1:8006"
		}, "loopback"},
		"bad asset id": {func(c *Config) { c.AssetID = "x" }, "asset_id"},
	}
	for name, tt := range tests {
		c := validConfig()
		tt.mutate(c)
		err := c.Validate()
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Validate() = %v, want error containing %q", name, err, tt.want)
		}
		if err != nil && strings.Contains(err.Error(), testPVESecret) {
			t.Errorf("%s: error leaks the Proxmox secret", name)
		}
	}
}

func TestValidateAcceptsVariants(t *testing.T) {
	c := validConfig()
	c.ServerURL = "http://10.0.0.2:8080"
	c.TLS.InsecureHTTP = true
	c.Collectors.Proxmox = ProxmoxOff
	c.Proxmox.TokenID = "garbage ignored when disabled"
	if err := c.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	c = validConfig()
	c.Proxmox.TokenID, c.Proxmox.TokenSecret = "infradash@pve!agent", testPVESecret
	if err := c.Validate(); err != nil {
		t.Fatalf("Validate with verified Proxmox TLS: %v", err)
	}
	if !c.ProxmoxOptions("ua", 0).VerifyTLS {
		t.Fatal("without a pin, Proxmox TLS must be verified")
	}
	c.Proxmox.FingerprintSHA256 = testProxmoxPin
	if o := c.ProxmoxOptions("ua", 0); o.VerifyTLS || o.FingerprintSHA256 == "" || o.InsecureSkipVerify {
		t.Fatalf("pinned options = %v", o)
	}
}

func TestTokenValidation(t *testing.T) {
	if err := ValidateEnrollToken(testEnrollToken); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "ide_short", testAgentToken, testEnrollToken + "x", "ide_" + strings.Repeat("é", 20)} {
		if err := ValidateEnrollToken(bad); err == nil {
			t.Errorf("ValidateEnrollToken(%q) accepted", bad)
		} else if bad != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("error echoes the token: %v", err)
		}
	}
}

func TestSecretsAreRedacted(t *testing.T) {
	c := validConfig()
	c.Proxmox.TokenSecret = testPVESecret
	var sb strings.Builder
	slog.New(slog.NewTextHandler(&sb, nil)).Info("cfg", "config", c)
	for _, out := range []string{c.String(), fmt.Sprintf("%v %+v %#v", c, c, c), sb.String()} {
		if strings.Contains(out, testAgentToken) || strings.Contains(out, testPVESecret) {
			t.Fatalf("secret leaked in %q", out)
		}
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "etc", "agent.yaml")
	c := validConfig()
	c.AssetID = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	c.AssetName = "web-01"
	c.Collectors.Proxmox = ProxmoxOn
	c.Proxmox.TokenID, c.Proxmox.TokenSecret, c.Proxmox.FingerprintSHA256 = "infradash@pve!agent", testPVESecret, testProxmoxPin
	if err := CheckWritable(path); err != nil {
		t.Fatalf("CheckWritable: %v", err)
	}
	if err := Save(path, c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", info.Mode(), err)
	}
	got, warnings, err := Load(path)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("Load = %v, %v", warnings, err)
	}
	if err := got.ValidateEnrolled(); err != nil {
		t.Fatal(err)
	}
	if *got != *c {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, c)
	}
}

func TestSaveRefusesInvalid(t *testing.T) {
	c := validConfig()
	c.ServerURL = "ftp://x"
	if err := Save(filepath.Join(t.TempDir(), "a.yaml"), c); err == nil {
		t.Fatal("invalid config saved")
	}
}

func TestLoadMissingAndPermissions(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Load(filepath.Join(dir, "missing.yaml")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file error = %v", err)
	}
	path := filepath.Join(dir, "agent.yaml")
	if err := os.WriteFile(path, []byte(fullYAML), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	_, warnings, err := Load(path)
	if err != nil || len(warnings) != 2 {
		t.Fatalf("warnings = %q, %v", warnings, err)
	}
	if w := PermissionWarnings(path, 0o640); len(w) != 0 {
		t.Fatalf("0640 must not warn: %q", w)
	}
}
