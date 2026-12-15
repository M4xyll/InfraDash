package enroll

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/infradash/infradash/internal/agent/collector"
	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/pkg/protocol"
)

const (
	enrollToken = "ide_0123456789abcdefghijABCDEFGHIJ0123456789"
	agentToken  = "ida_ZYXWVUTSRQponmlkjihg9876543210abcdefghij"
	agentID     = "3f1c2b4a-1111-4222-8333-444455556666"
	assetID     = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	pveSecret   = "8a1c3d2e-aaaa-bbbb-cccc-0123456789ab"
)

func fakeFacts(context.Context, *config.Config) (collector.EnrollFacts, error) {
	return collector.EnrollFacts{
		Host:         protocol.HostInfo{Hostname: "web-01", OS: "linux", Arch: "amd64"},
		MACAddresses: []string{"52:54:00:aa:bb:cc"},
		IPAddresses:  []string{"203.0.113.10"},
		Capabilities: []string{"docker"},
	}, nil
}

// enrollServer answers POST /api/agent/v1/enroll with handler.
func enrollServer(t *testing.T, handler func(w http.ResponseWriter, req protocol.EnrollRequest)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != protocol.PathEnroll {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		zr, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Fatalf("body not gzip: %v", err)
		}
		var req protocol.EnrollRequest
		if err := json.NewDecoder(zr).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		handler(w, req)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func okHandler(t *testing.T) func(http.ResponseWriter, protocol.EnrollRequest) {
	return func(w http.ResponseWriter, req protocol.EnrollRequest) {
		if req.Token != enrollToken || req.ProtocolVersion != protocol.Version || req.Host.Hostname != "web-01" ||
			req.Name != "frontend" || len(req.MACAddresses) != 1 || req.AgentVersion != "1.2.3" {
			t.Errorf("enroll request = %+v", req)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(protocol.EnrollResponse{
			AgentID: agentID, AgentToken: agentToken, AssetID: assetID, AssetName: "frontend\x1b[2J", Config: protocol.DefaultConfig,
		})
	}
}

func baseOptions(srvURL, dir string) Options {
	return Options{
		ServerURL: srvURL, Token: enrollToken, Name: "frontend", InsecureHTTP: true,
		Docker: true, Proxmox: config.ProxmoxAuto, ConfigPath: filepath.Join(dir, "agent.yaml"),
	}
}

func deps() Deps { return Deps{Version: "1.2.3", UserAgent: "infradash-agent/1.2.3", Facts: fakeFacts} }

func TestEnrollWritesCompleteConfig(t *testing.T) {
	srv, _ := enrollServer(t, okHandler(t))
	dir := t.TempDir()
	o := baseOptions(srv.URL, dir)
	o.Proxmox = config.ProxmoxOn
	o.ProxmoxTokenID, o.ProxmoxTokenSecret = "infradash@pve!agent", pveSecret
	o.ProxmoxFingerprint = strings.Repeat("ab", 32)

	res, err := Run(context.Background(), o, deps())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.AgentID != agentID || res.AssetID != assetID || res.AssetName != "frontend[2J" {
		t.Fatalf("result = %+v", res)
	}
	info, err := os.Stat(o.ConfigPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v, %v", info, err)
	}
	cfg, _, err := config.Load(o.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ValidateEnrolled(); err != nil {
		t.Fatal(err)
	}
	if cfg.AgentToken != agentToken || cfg.ServerURL != srv.URL || !cfg.TLS.InsecureHTTP || !cfg.Collectors.Docker ||
		cfg.Collectors.Proxmox != config.ProxmoxOn || cfg.Proxmox.TokenSecret != pveSecret || cfg.Proxmox.URL != config.DefaultProxmoxURL {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestEnrollRefusesToOverwrite(t *testing.T) {
	srv, hits := enrollServer(t, okHandler(t))
	dir := t.TempDir()
	o := baseOptions(srv.URL, dir)
	if _, err := Run(context.Background(), o, deps()); err != nil {
		t.Fatal(err)
	}
	_, err := Run(context.Background(), o, deps())
	if !errors.Is(err, ErrAlreadyEnrolled) || !strings.Contains(err.Error(), "already enrolled") || hits.Load() != 1 {
		t.Fatalf("second enroll = %v (hits %d)", err, hits.Load())
	}
	o.Force = true
	if _, err := Run(context.Background(), o, deps()); err != nil || hits.Load() != 2 {
		t.Fatalf("forced enroll = %v", err)
	}
}

func TestEnrollServerErrors(t *testing.T) {
	tests := []struct {
		status int
		code   string
		want   []string
	}{
		{http.StatusUnauthorized, "invalid_token", []string{"401", "invalid_token", "Add agent"}},
		{http.StatusConflict, "conflict", []string{"409", "conflict"}},
		{http.StatusTooManyRequests, "rate_limited", []string{"429", "rate_limited"}},
		{http.StatusUpgradeRequired, "unsupported_protocol", []string{"426", "unsupported_protocol"}},
	}
	for _, tt := range tests {
		srv, _ := enrollServer(t, func(w http.ResponseWriter, _ protocol.EnrollRequest) {
			w.WriteHeader(tt.status)
			_, _ = w.Write([]byte(`{"error":{"code":"` + tt.code + `","message":"nope"}}`))
		})
		dir := t.TempDir()
		o := baseOptions(srv.URL, dir)
		_, err := Run(context.Background(), o, deps())
		if err == nil {
			t.Fatalf("HTTP %d accepted", tt.status)
		}
		for _, w := range tt.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("HTTP %d: %q lacks %q", tt.status, err, w)
			}
		}
		if strings.Contains(err.Error(), enrollToken) {
			t.Errorf("error leaks the token: %v", err)
		}
		if _, statErr := os.Stat(o.ConfigPath); statErr == nil {
			t.Errorf("HTTP %d: config written", tt.status)
		}
	}
}

func TestEnrollValidatesBeforeContactingServer(t *testing.T) {
	srv, hits := enrollServer(t, okHandler(t))
	dir := t.TempDir()
	cases := map[string]func(*Options){
		"bad token":        func(o *Options) { o.Token = "ide_short" },
		"no token":         func(o *Options) { o.Token = "" },
		"http not allowed": func(o *Options) { o.InsecureHTTP = false },
		"bad tls pin": func(o *Options) {
			o.ServerURL = "https://dash.example.com"
			o.InsecureHTTP = false
			o.TLSFingerprint = "zz"
		},
		"proxmox no secret":   func(o *Options) { o.Proxmox = config.ProxmoxOn; o.ProxmoxTokenID = "infradash@pve!agent" },
		"proxmox bad tokenid": func(o *Options) { o.ProxmoxTokenID, o.ProxmoxTokenSecret = "root", pveSecret },
		"name control chars":  func(o *Options) { o.Name = "bad\nname" },
	}
	for name, mutate := range cases {
		o := baseOptions(srv.URL, dir)
		mutate(&o)
		if _, err := Run(context.Background(), o, deps()); err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), pveSecret) {
			t.Errorf("%s: error leaks the Proxmox secret", name)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("server contacted %d times for invalid input", hits.Load())
	}
}

func TestEnrollRejectsInvalidServerAnswer(t *testing.T) {
	srv, _ := enrollServer(t, func(w http.ResponseWriter, _ protocol.EnrollRequest) {
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(protocol.EnrollResponse{AgentID: agentID, AgentToken: "ida_bad\r\nX-Injected: 1"})
	})
	o := baseOptions(srv.URL, t.TempDir())
	if _, err := Run(context.Background(), o, deps()); err == nil {
		t.Fatal("invalid agent token accepted")
	}
	if _, err := os.Stat(o.ConfigPath); err == nil {
		t.Fatal("config written for an invalid answer")
	}
}

func TestEnrollProxmoxOffDropsSection(t *testing.T) {
	srv, _ := enrollServer(t, okHandler(t))
	o := baseOptions(srv.URL, t.TempDir())
	o.Proxmox = config.ProxmoxOff
	o.ProxmoxTokenID, o.ProxmoxTokenSecret = "infradash@pve!agent", pveSecret
	if _, err := Run(context.Background(), o, deps()); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(o.ConfigPath)
	if strings.Contains(string(data), pveSecret) || !strings.Contains(string(data), "proxmox: false") {
		t.Fatalf("config = %s", data)
	}
}

func TestEnrollUnwritableConfigDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	srv, hits := enrollServer(t, okHandler(t))
	dir := t.TempDir()
	ro := filepath.Join(dir, "ro")
	if err := os.Mkdir(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	o := baseOptions(srv.URL, ro)
	if _, err := Run(context.Background(), o, deps()); err == nil || hits.Load() != 0 {
		t.Fatalf("err = %v, hits = %d (token must not be consumed)", err, hits.Load())
	}
}

func TestOptionsStringHidesSecrets(t *testing.T) {
	o := Options{Token: enrollToken, ProxmoxTokenSecret: pveSecret}
	if s := o.String(); strings.Contains(s, enrollToken) || strings.Contains(s, pveSecret) {
		t.Fatalf("String leaks: %s", s)
	}
}
