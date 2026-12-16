package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/transport"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		current, candidate string
		want               bool
	}{
		{"3.0.0", "3.0.1", true},
		{"3.0.0", "3.1.0", true},
		{"3.0.9", "3.1.0", true},
		{"3.1.0", "3.1.0", false},
		{"3.1.0", "3.0.9", false},
		{"3.1", "3.1.0", false}, // missing part = 0
		{"3.1.0", "3.1", false},
		{"v3.0.0", "v3.0.1", true},
		{"dev", "3.9.0", false},         // unparseable never updates
		{"3.0.0", "dev", false},         //
		{"3.0.0-dirty", "3.0.1", false}, // suffix → unparseable
		{"", "3.0.1", false},
		{"3.0.0", "", false},
	}
	for _, c := range cases {
		if got := IsNewer(c.current, c.candidate); got != c.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", c.current, c.candidate, got, c.want)
		}
	}
}

var testAgentToken = "ida_" + strings.Repeat("a", 40)

// newFakeServer answers /api/agent/v1/update with info(base) and serves the
// binary at {base}/download/infradash-agent.
func newFakeServer(t *testing.T, info func(base string) string, binary []byte) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/api/agent/v1/update", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(info(srv.URL)))
	})
	mux.HandleFunc("/download/infradash-agent", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(binary)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func testClient(t *testing.T, base string) *transport.Client {
	t.Helper()
	cl, err := transport.New(transport.Options{
		ServerURL: base, AgentToken: testAgentToken, InsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("transport.New: %v", err)
	}
	return cl
}

func TestAgentCheckAndApply(t *testing.T) {
	newBinary := []byte("new-binary-bytes")
	sum := sha256.Sum256(newBinary)
	digest := hex.EncodeToString(sum[:])
	srv := newFakeServer(t, func(base string) string {
		return `{"version":"3.1.0","protocol_version":1,"download_url":"` + base + `/download/infradash-agent","sha256":"` + digest + `","size":16}`
	}, newBinary)

	dir := t.TempDir()
	exe := filepath.Join(dir, "infradash-agent")
	a := New(Options{Client: testClient(t, srv.URL), Current: "3.0.0", CheckInterval: time.Hour})
	a.now = func() time.Time { return time.Unix(0, 0) }
	a.exePath = exe

	if err := a.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}
	ok, version := a.Available()
	if !ok || version != "3.1.0" {
		t.Fatalf("Available() = %v, %q", ok, version)
	}
	if err := a.Apply(context.Background()); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatalf("read replaced binary: %v", err)
	}
	if string(got) != string(newBinary) {
		t.Fatalf("replaced binary = %q", got)
	}
	st, err := os.Stat(exe)
	if err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, err = %v", st.Mode(), err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("%d files left in %v", len(entries), dir)
	}
}

func TestAgentChecksumMismatch(t *testing.T) {
	srv := newFakeServer(t, func(base string) string {
		return `{"version":"3.1.0","protocol_version":1,"download_url":"` + base + `/download/infradash-agent","sha256":"` + strings.Repeat("0", 64) + `","size":16}`
	}, []byte("trojan-binary"))

	dir := t.TempDir()
	exe := filepath.Join(dir, "infradash-agent")
	if err := os.WriteFile(exe, []byte("running"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := New(Options{Client: testClient(t, srv.URL), Current: "3.0.0"})
	a.exePath = exe
	if err := a.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if err := a.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("Apply err = %v, want checksum mismatch", err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "running" {
		t.Fatalf("running binary was modified: %q", got)
	}
}

func TestMaybeUpdateSchedule(t *testing.T) {
	good := sha256.Sum256([]byte("new-binary"))
	infoJSON := `{"version":"3.1.0","protocol_version":1,"download_url":"DOWNLOAD","sha256":"` + hex.EncodeToString(good[:]) + `","size":10}`
	srv := newFakeServer(t, func(base string) string {
		return strings.ReplaceAll(infoJSON, "DOWNLOAD", base+"/download/infradash-agent")
	}, []byte("new-binary"))
	a := New(Options{Client: testClient(t, srv.URL), Current: "3.0.0", CheckInterval: time.Hour})
	a.exePath = filepath.Join(t.TempDir(), "exe")

	clock := time.Unix(0, 0)
	a.now = func() time.Time { return clock }
	if err := a.MaybeUpdate(context.Background()); !errors.Is(err, ErrRestart) {
		t.Fatalf("first MaybeUpdate err = %v, want ErrRestart", err)
	}
	// Within the interval: no request is even attempted, so a broken server
	// would go unnoticed.
	clock = clock.Add(time.Minute)
	srv.Close()
	if err := a.MaybeUpdate(context.Background()); err != nil {
		t.Fatalf("MaybeUpdate within interval: %v", err)
	}
	// After the interval the check runs again — against a now-closed server.
	clock = clock.Add(2 * time.Hour)
	if err := a.MaybeUpdate(context.Background()); err == nil || !strings.Contains(err.Error(), "update check") {
		t.Fatalf("MaybeUpdate after interval err = %v, want a check error", err)
	}
}
