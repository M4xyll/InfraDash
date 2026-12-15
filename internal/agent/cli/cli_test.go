package cli

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/state"
	"github.com/infradash/infradash/pkg/protocol"
)

const (
	testAgentID    = "0b5c3e8e-2f7a-4f43-9d55-6b1e0c7d9a10"
	testAgentToken = "ida_" + "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789AbCd"
	testEnrollTok  = "ide_" + "ZyXwVuTsRqPoNmLkJiHgFeDcBa9876543210ZyXw"
)

// runCLI runs Main with captured output and the given environment.
func runCLI(t *testing.T, vars map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := Env{
		Stdout: &out, Stderr: &errOut, Version: "1.2.3",
		Getenv:     func(k string) string { return vars[k] },
		IsTerminal: func(io.Writer) bool { return false },
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	code = Main(ctx, args, env)
	return code, out.String(), errOut.String()
}

// writeConfig saves an enrolled config pointing at serverURL.
func writeConfig(t *testing.T, serverURL string) (path string, cfg *config.Config) {
	t.Helper()
	dir := t.TempDir()
	cfg = config.Default()
	cfg.ServerURL = serverURL
	cfg.TLS.InsecureHTTP = true
	cfg.AgentID, cfg.AgentToken = testAgentID, testAgentToken
	cfg.AssetName = "web-01"
	cfg.Collectors.Docker = false
	cfg.Collectors.Proxmox = config.ProxmoxOff
	cfg.StateFile = filepath.Join(dir, "state.json")
	path = filepath.Join(dir, "agent.yaml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	return path, cfg
}

func TestUsageErrors(t *testing.T) {
	cases := []struct {
		args []string
		want int
	}{
		{nil, ExitUsage},
		{[]string{"bogus"}, ExitUsage},
		{[]string{"help"}, ExitOK},
		{[]string{"status", "extra"}, ExitUsage},
		{[]string{"status", "--nope"}, ExitUsage},
		{[]string{"version", "--help"}, ExitOK},
		{[]string{"enroll"}, ExitUsage},
		{[]string{"enroll", "--server", "https://dash.example.com", "--proxmox", "maybe"}, ExitUsage},
		{[]string{"run", "--config", filepath.Join(t.TempDir(), "missing.yaml")}, ExitUsage},
	}
	for _, c := range cases {
		if code, _, _ := runCLI(t, nil, c.args...); code != c.want {
			t.Errorf("%v: exit %d, want %d", c.args, code, c.want)
		}
	}
}

func TestVersionJSON(t *testing.T) {
	code, out, _ := runCLI(t, nil, "version", "--json")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"version", "protocol_version", "go", "os", "arch"} {
		if _, ok := v[k]; !ok {
			t.Errorf("missing key %q in %s", k, out)
		}
	}
	if v["version"] != "1.2.3" || v["protocol_version"] != float64(protocol.Version) {
		t.Errorf("unexpected %s", out)
	}
}

func TestStatusJSONNotEnrolled(t *testing.T) {
	code, out, stderr := runCLI(t, nil, "status", "--json", "--config", filepath.Join(t.TempDir(), "agent.yaml"))
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var s map[string]any
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("%v: %q", err, out)
	}
	for _, k := range []string{"enrolled", "agent_id", "asset_id", "server_url", "last_report_at", "last_success", "last_error", "last_inventory_at", "version"} {
		if _, ok := s[k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}
	if s["enrolled"] != false || s["last_report_at"] != nil {
		t.Errorf("unexpected %s", out)
	}
	if !strings.Contains(stderr, "no configuration") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestStatusJSONEnrolled(t *testing.T) {
	path, cfg := writeConfig(t, "http://127.0.0.1:9")
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if err := state.Save(cfg.StateFile, &state.State{
		AgentID: testAgentID, ServerURL: cfg.ServerURL, LastReportAt: &at, LastSuccess: true, LastInventoryAt: &at,
	}); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, nil, "status", "--json", "--config", path)
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var s state.Status
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatal(err)
	}
	if !s.Enrolled || s.AgentID != testAgentID || !s.LastSuccess || s.LastReportAt == nil || !s.LastReportAt.Equal(at) || s.AssetName != "web-01" {
		t.Errorf("unexpected status %s", out)
	}
	if strings.Contains(out, testAgentToken) {
		t.Fatal("status leaked the agent token")
	}

	// Human output also works and never shows the token.
	code, human, _ := runCLI(t, nil, "status", "--config", path)
	if code != ExitOK || !strings.Contains(human, "enrolled as web-01") || strings.Contains(human, testAgentToken) {
		t.Errorf("human status (exit %d):\n%s", code, human)
	}
}

func TestEnrollReadsTokenFromEnvironment(t *testing.T) {
	var got protocol.EnrollRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != protocol.PathEnroll {
			http.NotFound(w, r)
			return
		}
		body := io.Reader(r.Body)
		if r.Header.Get("Content-Encoding") == "gzip" {
			zr, err := gzip.NewReader(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			body = zr
		}
		if err := json.NewDecoder(body).Decode(&got); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.EnrollResponse{
			AgentID: testAgentID, AgentToken: testAgentToken, AssetName: "web-01", Config: protocol.DefaultConfig,
		})
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "agent.yaml")
	vars := map[string]string{"INFRADASH_ENROLL_TOKEN": testEnrollTok}
	code, out, stderr := runCLI(t, vars, "enroll", "--server", srv.URL, "--insecure-http", "--docker=false", "--proxmox=false", "--name", "web-01", "--config", path)
	if code != ExitOK {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, out, stderr)
	}
	if got.Token != testEnrollTok || got.Name != "web-01" {
		t.Errorf("server received token set=%t, name %q", got.Token != "", got.Name)
	}
	for _, s := range []string{out, stderr} {
		if strings.Contains(s, testEnrollTok) || strings.Contains(s, testAgentToken) {
			t.Fatal("enroll printed a secret")
		}
	}
	if strings.Contains(stderr, "process list") {
		t.Error("warned about --token although the environment variable was used")
	}
	cfg, _, err := config.Load(path)
	if err != nil || cfg.AgentToken != testAgentToken || cfg.Collectors.Docker {
		t.Fatalf("written config: %v %+v", err, cfg)
	}

	// A second enrollment without --force is refused; --token warns.
	code, _, stderr = runCLI(t, nil, "enroll", "--server", srv.URL, "--insecure-http", "--token", testEnrollTok, "--config", path)
	if code != ExitFailure || !strings.Contains(stderr, "process list") || !strings.Contains(stderr, "--force") {
		t.Errorf("re-enroll: exit %d stderr %q", code, stderr)
	}
}

func TestCheckReportsUnreachableServer(t *testing.T) {
	path, _ := writeConfig(t, "http://127.0.0.1:1")
	code, out, _ := runCLI(t, nil, "check", "--config", path)
	if code != ExitFailure {
		t.Fatalf("exit %d, want %d\n%s", code, ExitFailure, out)
	}
	for _, want := range []string{"Live metrics", "Filesystems", "Collectors", "server unreachable", "problem(s) found"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, testAgentToken) || strings.Contains(out, "\x1b[") {
		t.Error("check printed the token or color codes to a non-terminal")
	}
}

func TestCheckReachableServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("check sent credentials to the public version endpoint")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"version":"9.9.9","protocol_version":1}`)
	}))
	defer srv.Close()
	path, _ := writeConfig(t, srv.URL)
	code, out, _ := runCLI(t, nil, "check", "--config", path)
	if !strings.Contains(out, "server 9.9.9 answered") {
		t.Fatalf("output lacks the server answer:\n%s", out)
	}
	// Collectors depend on the test host: the exit code must match the
	// printed failures.
	if failed := strings.Contains(out, "✖"); failed != (code == ExitFailure) {
		t.Errorf("exit %d inconsistent with output:\n%s", code, out)
	}
}

func TestCheckWithoutConfig(t *testing.T) {
	code, out, _ := runCLI(t, nil, "check", "--config", filepath.Join(t.TempDir(), "missing.yaml"))
	if code != ExitFailure || !strings.Contains(out, "skipped: no configuration") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestUseColor(t *testing.T) {
	tty := func(io.Writer) bool { return true }
	env := Env{IsTerminal: tty, Getenv: func(string) string { return "" }}
	if !env.useColor(os.Stdout) {
		t.Error("color expected on a terminal")
	}
	env.Getenv = func(k string) string {
		if k == "NO_COLOR" {
			return "1"
		}
		return ""
	}
	if env.useColor(os.Stdout) {
		t.Error("NO_COLOR ignored")
	}
	env.Getenv = func(k string) string {
		if k == "TERM" {
			return "dumb"
		}
		return ""
	}
	if env.useColor(os.Stdout) {
		t.Error("TERM=dumb ignored")
	}
}
