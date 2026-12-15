package proxmox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewValidatesOptions(t *testing.T) {
	base := Options{BaseURL: "https://pve.example.com:8006", TokenID: testTokenID, TokenSecret: testSecret, VerifyTLS: true}
	tests := []struct {
		name   string
		mutate func(*Options)
	}{
		{"empty url", func(o *Options) { o.BaseURL = "" }},
		{"bad scheme", func(o *Options) { o.BaseURL = "ftp://pve:8006" }},
		{"http remote", func(o *Options) { o.BaseURL = "http://pve.example.com:8006" }},
		{"http private ip", func(o *Options) { o.BaseURL = "http://10.0.0.11:8006" }},
		{"credentials in url", func(o *Options) { o.BaseURL = "https://root:pw@pve:8006" }},
		{"query in url", func(o *Options) { o.BaseURL = "https://pve:8006/?x=1" }},
		{"no host", func(o *Options) { o.BaseURL = "https:///api2/json" }},
		{"token without realm", func(o *Options) { o.TokenID = "root!agent" }},
		{"token without name", func(o *Options) { o.TokenID = "root@pam" }},
		{"token with newline", func(o *Options) { o.TokenID = "root@pam!a\nb" }},
		{"empty secret", func(o *Options) { o.TokenSecret = "" }},
		{"secret with space", func(o *Options) { o.TokenSecret = "abc def" }},
		{"secret with crlf", func(o *Options) { o.TokenSecret = "abc\r\nX-Evil: 1" }},
		{"no tls mode", func(o *Options) { o.VerifyTLS = false }},
		{"bad fingerprint", func(o *Options) { o.FingerprintSHA256 = "AB:CD" }},
		{"non hex fingerprint", func(o *Options) { o.FingerprintSHA256 = strings.Repeat("ZZ", 32) }},
		{"bad fingerprint with custom client", func(o *Options) { o.FingerprintSHA256 = "AB"; o.HTTPClient = &http.Client{} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := base
			tt.mutate(&o)
			_, err := New(o)
			if !errors.Is(err, ErrInvalidOptions) {
				t.Fatalf("New() error = %v, want ErrInvalidOptions", err)
			}
			if strings.Contains(err.Error(), testSecret) {
				t.Fatalf("error leaks the secret: %v", err)
			}
		})
	}
}

func TestNewNormalizesBaseURL(t *testing.T) {
	tests := map[string]string{
		"https://pve.example.com:8006":             "https://pve.example.com:8006",
		"https://pve.example.com:8006/":            "https://pve.example.com:8006",
		"https://pve.example.com:8006/api2/json":   "https://pve.example.com:8006",
		"https://pve.example.com:8006/api2/json/":  "https://pve.example.com:8006",
		" https://proxy.example.com/pve/api2/json": "https://proxy.example.com/pve",
		"http://127.0.0.1:8006":                    "http://127.0.0.1:8006",
		"http://[::1]:8006":                        "http://[::1]:8006",
		"http://localhost:8006":                    "http://localhost:8006",
	}
	for in, want := range tests {
		c, err := New(Options{BaseURL: in, TokenID: testTokenID, TokenSecret: testSecret, VerifyTLS: true})
		if err != nil {
			t.Fatalf("New(%q): %v", in, err)
		}
		if got := c.BaseURL(); got != want {
			t.Errorf("BaseURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClientAndOptionsNeverPrintSecret(t *testing.T) {
	opts := Options{BaseURL: "https://pve:8006", TokenID: testTokenID, TokenSecret: testSecret, VerifyTLS: true}
	c, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	var logBuf strings.Builder
	slog.New(slog.NewTextHandler(&logBuf, nil)).Info("cfg", "opts", opts)
	outputs := []string{
		fmt.Sprintf("%v", c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c), fmt.Sprint(c),
		fmt.Sprintf("%v", opts), fmt.Sprintf("%+v", opts), fmt.Sprintf("%#v", opts), logBuf.String(),
	}
	for _, s := range outputs {
		if strings.Contains(s, testSecret) {
			t.Fatalf("formatted output leaks the secret: %s", s)
		}
	}
}

func TestPlainHTTPAllowedOnLoopback(t *testing.T) {
	var gotAuth, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotUA = r.Header.Get("Authorization"), r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"data":{"version":"8.3.2","release":"8.3","repoid":"abc"}}`))
	}))
	defer srv.Close()
	c, err := New(Options{BaseURL: srv.URL, TokenID: testTokenID, TokenSecret: testSecret, UserAgent: "test-agent/1"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	v, err := c.Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if v.Version != "8.3.2" || v.Release != "8.3" || v.RepoID != "abc" {
		t.Errorf("Version = %+v", v)
	}
	if want := "PVEAPIToken=" + testTokenID + "=" + testSecret; gotAuth != want {
		t.Errorf("Authorization = %q, want %q", gotAuth, want)
	}
	if gotUA != "test-agent/1" {
		t.Errorf("User-Agent = %q", gotUA)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	f := newFakePVE(t, map[string]route{
		"/version": {status: http.StatusFound, header: http.Header{"Location": {"https://evil.example.com/steal"}}},
		"/steal":   {body: `{"data":{}}`},
	})
	_, err := f.client(t).Version(context.Background())
	if StatusCode(err) != http.StatusFound {
		t.Fatalf("error = %v, want HTTP 302 APIError", err)
	}
	if f.hitCount("/steal") != 0 {
		t.Fatal("redirect was followed")
	}
}

func TestResponseSizeLimit(t *testing.T) {
	big := `{"data":"` + strings.Repeat("a", MaxResponseBytes) + `"}`
	f := newFakePVE(t, map[string]route{"/version": {body: big}})
	_, err := f.client(t).Version(context.Background())
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("error = %v, want ErrResponseTooLarge", err)
	}
}

func TestContextTimeout(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	c, err := New(Options{BaseURL: srv.URL, TokenID: testTokenID, TokenSecret: testSecret})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = c.Version(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want DeadlineExceeded", err)
	}
	if !strings.Contains(err.Error(), "/version") || strings.Contains(err.Error(), testSecret) {
		t.Fatalf("error should carry the path and not the secret: %v", err)
	}
}

func TestClientTimeoutOption(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	c, err := New(Options{BaseURL: srv.URL, TokenID: testTokenID, TokenSecret: testSecret, Timeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := c.Version(context.Background()); err == nil {
		t.Fatal("expected a timeout error")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("timeout option not applied")
	}
}

func TestHTTPClientOverrideStillBlocksRedirects(t *testing.T) {
	f := newFakePVE(t, map[string]route{
		"/version": {status: http.StatusMovedPermanently, header: http.Header{"Location": {"/api2/json/other"}}},
		"/other":   {body: `{"data":{"version":"x"}}`},
	})
	hc := f.srv.Client() // trusts the test certificate
	c, err := New(Options{BaseURL: f.srv.URL, TokenID: testTokenID, TokenSecret: testSecret, VerifyTLS: true, HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Version(context.Background()); StatusCode(err) != http.StatusMovedPermanently {
		t.Fatalf("error = %v, want 301", err)
	}
	if f.hitCount("/other") != 0 {
		t.Fatal("redirect was followed")
	}
	if hc.CheckRedirect != nil {
		t.Fatal("caller's http.Client was mutated")
	}
}

func TestDecodeErrorIsReported(t *testing.T) {
	f := newFakePVE(t, map[string]route{"/version": {body: `<html>not json</html>`}})
	if _, err := f.client(t).Version(context.Background()); err == nil || !strings.Contains(err.Error(), "decode") {
		t.Fatalf("error = %v, want decode error", err)
	}
}
