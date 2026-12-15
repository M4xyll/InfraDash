package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, &out, &errOut); code != exitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "infradash-server dev") {
		t.Fatalf("unexpected version output %q", out.String())
	}
}

func TestRunRejectsBadUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--nope"}, &out, &errOut); code != exitConfig {
		t.Fatalf("unknown flag: exit %d", code)
	}
	if code := run([]string{"serve"}, &out, &errOut); code != exitConfig {
		t.Fatalf("positional argument: exit %d", code)
	}
}

func TestRunConfigError(t *testing.T) {
	t.Setenv("INFRADASH_DATABASE_URL", "")
	t.Setenv("INFRADASH_DATABASE_URL_FILE", "")
	t.Setenv("INFRADASH_SECRET_KEY", "")
	t.Setenv("INFRADASH_SECRET_KEY_FILE", "")
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != exitConfig {
		t.Fatalf("exit %d", code)
	}
	msg := errOut.String()
	if !strings.Contains(msg, "invalid configuration") || !strings.Contains(msg, "  - INFRADASH_DATABASE_URL is required") ||
		!strings.Contains(msg, "INFRADASH_SECRET_KEY is required") {
		t.Fatalf("unclear configuration error:\n%s", msg)
	}
}

func TestPrintConfigError(t *testing.T) {
	var buf bytes.Buffer
	printConfigError(&buf, errors.Join(errors.New("A is wrong"), errors.New("B is wrong")))
	if !strings.Contains(buf.String(), "  - A is wrong\n  - B is wrong\n") {
		t.Fatalf("unexpected output %q", buf.String())
	}
}

func TestHealthURL(t *testing.T) {
	tests := []struct {
		listen string
		tls    bool
		want   string
	}{
		{":8080", false, "http://127.0.0.1:8080/healthz"},
		{"0.0.0.0:9000", false, "http://127.0.0.1:9000/healthz"},
		{"[::]:8080", true, "https://127.0.0.1:8080/healthz"},
		{"10.1.2.3:8080", false, "http://10.1.2.3:8080/healthz"},
		{"[::1]:8443", true, "https://[::1]:8443/healthz"},
		{"localhost:8080", false, "http://localhost:8080/healthz"},
	}
	for _, tt := range tests {
		got, err := healthURL(tt.listen, tt.tls)
		if err != nil || got != tt.want {
			t.Errorf("healthURL(%q, %v) = %q, %v; want %q", tt.listen, tt.tls, got, err, tt.want)
		}
	}
	if _, err := healthURL("8080", false); err == nil {
		t.Fatal("invalid listen address accepted")
	}
}

func TestEnvOrFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "listen")
	if err := os.WriteFile(path, []byte(" :9090\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"A": "direct", "B_FILE": path, "C_FILE": filepath.Join(t.TempDir(), "missing")}
	getenv := func(k string) string { return env[k] }
	if v, err := envOrFile(getenv, "A"); err != nil || v != "direct" {
		t.Fatalf("A = %q, %v", v, err)
	}
	if v, err := envOrFile(getenv, "B"); err != nil || v != ":9090" {
		t.Fatalf("B = %q, %v", v, err)
	}
	if _, err := envOrFile(getenv, "C"); err == nil {
		t.Fatal("missing file must be an error")
	}
	if v, err := envOrFile(getenv, "D"); err != nil || v != "" {
		t.Fatalf("D = %q, %v", v, err)
	}
}

func TestProbeHealthPlain(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	getenv := func(k string) string {
		if k == "INFRADASH_LISTEN" {
			return srv.Listener.Addr().String()
		}
		return ""
	}
	var errOut bytes.Buffer
	if code := runHealthcheck(getenv, &errOut); code != exitOK {
		t.Fatalf("healthy server: exit %d (%s)", code, errOut.String())
	}
	status = http.StatusServiceUnavailable
	if code := runHealthcheck(getenv, &errOut); code != exitError {
		t.Fatalf("unhealthy server: exit %d", code)
	}
}

func TestProbeHealthTLSPinned(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	pemData := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(certPath, pemData, 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"INFRADASH_LISTEN":   srv.Listener.Addr().String(),
		"INFRADASH_TLS_CERT": certPath,
		"INFRADASH_TLS_KEY":  "/unused",
	}
	getenv := func(k string) string { return env[k] }
	if err := probeHealth(getenv); err != nil {
		t.Fatalf("pinned certificate rejected: %v", err)
	}

	// A PEM whose first block is not a certificate is skipped over.
	mixed := filepath.Join(dir, "mixed.pem")
	data := append(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1}}), pemData...)
	if err := os.WriteFile(mixed, data, 0o600); err != nil {
		t.Fatal(err)
	}
	env["INFRADASH_TLS_CERT"] = mixed
	if err := probeHealth(getenv); err != nil {
		t.Fatalf("certificate after another PEM block rejected: %v", err)
	}

	// Any other certificate must be rejected.
	otherPath := filepath.Join(dir, "other.pem")
	if err := os.WriteFile(otherPath, selfSignedPEM(t), 0o600); err != nil {
		t.Fatal(err)
	}
	env["INFRADASH_TLS_CERT"] = otherPath
	if err := probeHealth(getenv); err == nil {
		t.Fatal("certificate mismatch must fail the probe")
	}
}

func selfSignedPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "other"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
