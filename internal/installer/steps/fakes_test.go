package steps

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testToken        = "ide_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789ABCD"
	testProxmoxValue = "5f0b9d0c-1f2e-4a5b-9c7d-0123456789ab"
	testAssetID      = "6b1d3c3e-9a7f-4c55-8f0e-2b4e1d9c7a10"
)

// fakeFS is an OSFS rooted in a temp dir that records chown calls instead
// of performing them (tests run unprivileged).
type fakeFS struct {
	OSFS
	mu     sync.Mutex
	chowns map[string][2]int
}

func (f *fakeFS) Chown(name string, uid, gid int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.Stat(name); err != nil {
		return err
	}
	f.chowns[name] = [2]int{uid, gid}
	return nil
}

// fakeClock advances instantly when waited on.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Millisecond)
	return c.now
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	c.now = c.now.Add(d)
	t := c.now
	c.mu.Unlock()
	ch := make(chan time.Time, 1)
	ch <- t
	return ch
}

// fakeRunner emulates the host tools and the agent CLI against the fake FS.
type fakeRunner struct {
	t        *testing.T
	fs       *fakeFS
	paths    Paths
	clock    *fakeClock
	mu       sync.Mutex
	calls    []Command
	active   bool // service running
	started  bool
	proxmox  bool
	tokenSet bool
	failOn   string // command prefix that must fail
}

func (r *fakeRunner) LookPath(name string) (string, error) {
	if name == "pveversion" && !r.proxmox {
		return "", fmt.Errorf("not found")
	}
	return "/usr/bin/" + name, nil
}

func (r *fakeRunner) record(c Command) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}

func (r *fakeRunner) commandLines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.calls))
	for _, c := range r.calls {
		out = append(out, filepath.Base(c.Path)+" "+strings.Join(c.Args, " "))
	}
	return out
}

func (r *fakeRunner) Run(_ context.Context, c Command) (CmdResult, error) {
	r.record(c)
	line := filepath.Base(c.Path) + " " + strings.Join(c.Args, " ")
	if r.failOn != "" && strings.HasPrefix(line, r.failOn) {
		return CmdResult{ExitCode: 1}, &ExitError{Command: c.Path, ExitCode: 1, Stderr: "simulated failure"}
	}
	ok := func(out string) (CmdResult, error) { return CmdResult{Stdout: []byte(out)}, nil }
	fail := func(code int, msg string) (CmdResult, error) {
		return CmdResult{ExitCode: code}, &ExitError{Command: c.Path, ExitCode: code, Stderr: msg}
	}
	switch filepath.Base(c.Path) {
	case "getent":
		return fail(2, "")
	case "groupadd":
		r.appendLine(r.paths.Group, c.Args[len(c.Args)-1]+":x:990:")
		return ok("")
	case "useradd":
		r.appendLine(r.paths.Passwd, c.Args[len(c.Args)-1]+":x:990:990:InfraDash agent:/nonexistent:/usr/sbin/nologin")
		return ok("")
	case "usermod":
		r.addMember(c.Args[1], c.Args[2])
		return ok("")
	case "gpasswd", "userdel", "groupdel":
		return ok("")
	case "pveversion":
		return ok("pve-manager/8.3.2/3e76eec21c4a14a7 (running kernel: 6.8.12-5-pve)\n")
	case "pveum":
		return r.pveum(c)
	case "systemctl":
		return r.systemctl(c)
	case BinaryName:
		return r.agent(c)
	}
	return fail(127, "unknown command "+c.Path)
}

func (r *fakeRunner) pveum(c Command) (CmdResult, error) {
	args := strings.Join(c.Args, " ")
	switch {
	case strings.HasPrefix(args, "user token list"):
		if r.tokenSet {
			return CmdResult{Stdout: []byte(`[{"tokenid":"agent","privsep":0}]`)}, nil
		}
		return CmdResult{Stdout: []byte(`[]`)}, nil
	case strings.HasPrefix(args, "user token add"):
		r.tokenSet = true
		return CmdResult{Stdout: []byte(`{"full-tokenid":"infradash@pve!agent","info":{"privsep":"0"},"value":"` + testProxmoxValue + `"}`)}, nil
	case strings.HasPrefix(args, "user token remove"):
		r.tokenSet = false
	}
	return CmdResult{}, nil
}

func (r *fakeRunner) systemctl(c Command) (CmdResult, error) {
	switch c.Args[0] {
	case "is-active":
		if r.active {
			return CmdResult{}, nil
		}
		return CmdResult{ExitCode: 3}, &ExitError{Command: "systemctl", ExitCode: 3}
	case "enable":
		r.active, r.started = true, true
	case "stop", "disable":
		r.active = false
	}
	return CmdResult{}, nil
}

func jsonTime(t *time.Time) string {
	if t == nil {
		return "null"
	}
	return `"` + t.UTC().Format(time.RFC3339Nano) + `"`
}

func hasEnv(env []string, kv string) bool {
	for _, e := range env {
		if e == kv {
			return true
		}
	}
	return false
}

func (r *fakeRunner) appendLine(file, line string) {
	data, _ := r.fs.ReadFile(file)
	data = append(data, []byte(line+"\n")...)
	if err := r.fs.WriteFileAtomic(file, data, 0o644); err != nil {
		r.t.Fatalf("append %s: %v", file, err)
	}
}

func (r *fakeRunner) addMember(group, user string) {
	data, _ := r.fs.ReadFile(r.paths.Group)
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, group+":") {
			if strings.HasSuffix(l, ":") {
				lines[i] = l + user
			} else {
				lines[i] = l + "," + user
			}
		}
	}
	_ = r.fs.WriteFileAtomic(r.paths.Group, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// testHost bundles a fake system and an HTTP server publishing a binary.
type testHost struct {
	t      *testing.T
	root   string
	fs     *fakeFS
	runner *fakeRunner
	clock  *fakeClock
	sys    *System
	paths  Paths
	server *httptest.Server
	binary []byte
	served []byte // what the server actually sends (differs to simulate tampering)
}

type hostOptions struct {
	docker  bool
	proxmox bool
	root    bool
}

func newTestHost(t *testing.T, ho hostOptions) *testHost {
	t.Helper()
	root := t.TempDir()
	paths := DefaultPaths()
	ffs := &fakeFS{OSFS: OSFS{Root: root}, chowns: map[string][2]int{}}
	clock := &fakeClock{now: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
	h := &testHost{t: t, root: root, fs: ffs, clock: clock, paths: paths}
	h.runner = &fakeRunner{t: t, fs: ffs, paths: paths, clock: clock, proxmox: ho.proxmox}

	mkdir := func(p string) {
		if err := ffs.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, content string) {
		mkdir(filepath.Dir(p))
		if err := os.WriteFile(ffs.path(p), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkdir(paths.SystemdRunDir)
	mkdir("/usr/local/bin")
	write(paths.OSRelease, "PRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\n")
	write(paths.Passwd, "root:x:0:0:root:/root:/bin/bash\n")
	write(paths.Group, "root:x:0:\ndocker:x:998:\n")
	write("/usr/sbin/nologin", "")
	if ho.proxmox {
		write(paths.PVECert, string(selfSignedPEM(t)))
	}
	if ho.docker {
		mkdir(filepath.Dir(paths.DockerSocket))
		l, err := net.Listen("unix", ffs.path(paths.DockerSocket))
		if err != nil {
			t.Fatalf("docker socket: %v", err)
		}
		l.(*net.UnixListener).SetUnlinkOnClose(false)
		_ = l.Close()
	}

	h.binary = []byte("#!/bin/true\nfake agent binary " + strings.Repeat("x", 4096))
	h.served = h.binary
	h.server = httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.server.Close)

	euid := 1000
	if ho.root {
		euid = 0
	}
	h.sys = &System{
		FS: ffs, Runner: h.runner, Clock: clock,
		EUID: func() int { return euid }, GOOS: "linux", GOARCH: "amd64",
		Hostname: func() (string, error) { return "node-01", nil },
	}
	return h
}

func (h *testHost) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case PathVersion:
		w.Header().Set("Date", h.clock.Now().Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"version":"1.4.2","protocol_version":1}`))
	case "/api/agent/v1/download/checksums.txt":
		sum := sha256.Sum256(h.binary)
		fmt.Fprintf(w, "%s  linux-amd64-infradash-agent\n%s  linux-arm64-infradash-agent\n",
			hex.EncodeToString(sum[:]), strings.Repeat("ab", 32))
	case "/api/agent/v1/download/linux/amd64/infradash-agent":
		w.Header().Set("Content-Length", fmt.Sprint(len(h.served)))
		_, _ = w.Write(h.served)
	default:
		http.NotFound(w, r)
	}
}

func (h *testHost) options() Options {
	return Options{ServerURL: h.server.URL, Token: testToken, InsecureHTTP: true, Docker: ChoiceYes, Proxmox: ChoiceAuto}
}

// run executes a full engine run and returns the collected events.
func (h *testHost) run(opts Options) ([]Event, *Result, error) {
	h.t.Helper()
	var mu sync.Mutex
	var events []Event
	sink := SinkFunc(func(e Event) { mu.Lock(); events = append(events, e); mu.Unlock() })
	eng, err := NewEngine(context.Background(), Config{Options: opts, System: h.sys, Sink: sink})
	if err != nil {
		return nil, nil, err
	}
	res, err := eng.Run(context.Background())
	return events, res, err
}

func (h *testHost) fileMode(p string) fs.FileMode {
	fi, err := h.fs.Stat(p)
	if err != nil {
		h.t.Fatalf("stat %s: %v", p, err)
	}
	return fi.Mode().Perm()
}

// selfSignedPEM generates a throwaway self-signed certificate.
func selfSignedPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "pve-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
