package transport

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/agent/endpoint"
	"github.com/infradash/infradash/pkg/protocol"
)

const testToken = "ida_0123456789abcdefghijABCDEFGHIJ0123456789"

func newHTTPClient(t *testing.T, url string, mutate ...func(*Options)) *Client {
	t.Helper()
	o := Options{ServerURL: url, InsecureHTTP: true, AgentToken: testToken, UserAgent: "infradash-agent/1.2.3", Timeout: 2 * time.Second}
	for _, m := range mutate {
		m(&o)
	}
	c, err := New(o)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func errorBody(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	var e protocol.ErrorResponse
	e.Error.Code, e.Error.Message = code, msg
	_ = json.NewEncoder(w).Encode(e)
}

func TestReportSendsCompressedAuthenticatedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != protocol.PathReport {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization = %q", got)
		}
		if r.Header.Get("User-Agent") != "infradash-agent/1.2.3" || r.Header.Get("Content-Encoding") != "gzip" {
			t.Errorf("headers = %v", r.Header)
		}
		zr, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Fatalf("body is not gzip: %v", err)
		}
		var rep protocol.Report
		if err := json.NewDecoder(zr).Decode(&rep); err != nil || rep.AgentVersion != "1.2.3" {
			t.Errorf("decoded report = %+v, %v", rep, err)
		}
		_ = json.NewEncoder(w).Encode(protocol.ReportResponse{
			Config: protocol.AgentConfig{ReportIntervalSeconds: 30}, RequestInventory: true,
		})
	}))
	defer srv.Close()

	c := newHTTPClient(t, srv.URL+"/")
	resp, err := c.Report(context.Background(), &protocol.Report{ProtocolVersion: 1, AgentVersion: "1.2.3"})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if !resp.RequestInventory || resp.Config.ReportIntervalSeconds != 30 {
		t.Fatalf("response = %+v", resp)
	}
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		status   int
		code     string
		sentinel error
	}{
		{http.StatusUnauthorized, "unauthorized", ErrUnauthorized},
		{http.StatusUnauthorized, "invalid_token", ErrUnauthorized},
		{http.StatusRequestEntityTooLarge, "payload_too_large", ErrPayloadTooLarge},
		{http.StatusUpgradeRequired, "unsupported_protocol", ErrUnsupportedProtocol},
		{http.StatusConflict, "conflict", ErrConflict},
		{http.StatusTooManyRequests, "rate_limited", ErrRateLimited},
	}
	for _, tt := range tests {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "7")
			errorBody(w, tt.status, tt.code, "nope\x1b[31m\nred")
		}))
		c := newHTTPClient(t, srv.URL)
		_, err := c.Report(context.Background(), &protocol.Report{})
		srv.Close()
		if !errors.Is(err, tt.sentinel) {
			t.Errorf("HTTP %d: error %v does not match %v", tt.status, err, tt.sentinel)
			continue
		}
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != tt.code || strings.ContainsAny(apiErr.Message, "\x1b\n") {
			t.Errorf("HTTP %d: APIError = %+v", tt.status, apiErr)
		}
		if !strings.Contains(err.Error(), tt.code) {
			t.Errorf("HTTP %d: message %q lacks the code", tt.status, err)
		}
		if tt.status == http.StatusTooManyRequests {
			var rl *RateLimitedError
			if !errors.As(err, &rl) || rl.RetryAfter != 7*time.Second {
				t.Errorf("RateLimitedError = %+v", rl)
			}
		}
	}
}

func TestServerErrorIsRetryable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "<html>proxy error</html>")
	}))
	defer srv.Close()
	_, err := newHTTPClient(t, srv.URL).Report(context.Background(), &protocol.Report{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.Retryable() || apiErr.Code != "" || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("error = %v", err)
	}
}

func TestLocalPayloadLimit(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	rep := &protocol.Report{Inventory: &protocol.Inventory{Host: protocol.HostInfo{Hostname: strings.Repeat("x", protocol.MaxReportBytes)}}}
	_, err := newHTTPClient(t, srv.URL).Report(context.Background(), rep)
	if !errors.Is(err, ErrPayloadTooLarge) || hits.Load() != 0 {
		t.Fatalf("err = %v, hits = %d", err, hits.Load())
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	var followed atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed.Store(true) }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	_, err := newHTTPClient(t, srv.URL).Report(context.Background(), &protocol.Report{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTemporaryRedirect || followed.Load() {
		t.Fatalf("err = %v, followed = %v", err, followed.Load())
	}
}

func TestResponseSizeLimitAndTimeout(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"version":"`+strings.Repeat("9", MaxResponseBytes)+`"}`)
	}))
	defer big.Close()
	if _, err := newHTTPClient(t, big.URL).ServerVersion(context.Background()); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("oversized response: %v", err)
	}

	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(release)
	c := newHTTPClient(t, slow.URL, func(o *Options) { o.Timeout = 100 * time.Millisecond })
	if _, err := c.ServerVersion(context.Background()); err == nil {
		t.Fatal("timeout not enforced")
	}
}

func TestServerVersionAndEnroll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case PathVersion:
			if r.Header.Get("Authorization") != "" {
				t.Error("credentials sent to the public version endpoint")
			}
			_, _ = io.WriteString(w, `{"version":"1.4.0","protocol_version":1}`)
		case protocol.PathEnroll:
			if r.Header.Get("Authorization") != "" {
				t.Error("enroll must carry the token in the body only")
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(protocol.EnrollResponse{AgentID: "a", AgentToken: testToken})
		}
	}))
	defer srv.Close()
	c := newHTTPClient(t, srv.URL, func(o *Options) { o.AgentToken = "" })
	v, err := c.ServerVersion(context.Background())
	if err != nil || v.Version != "1.4.0" || !v.Compatible() {
		t.Fatalf("version = %+v, %v", v, err)
	}
	resp, err := c.Enroll(context.Background(), &protocol.EnrollRequest{Token: "ide_x"})
	if err != nil || resp.AgentToken != testToken {
		t.Fatalf("enroll = %+v, %v", resp, err)
	}
	if _, err := c.Report(context.Background(), &protocol.Report{}); !errors.Is(err, errNoToken) {
		t.Fatalf("report without token = %v", err)
	}
}

func TestNewValidation(t *testing.T) {
	if _, err := New(Options{ServerURL: "http://dash"}); err == nil {
		t.Fatal("plain http accepted without InsecureHTTP")
	}
	if _, err := New(Options{ServerURL: "http://dash", InsecureHTTP: true, FingerprintSHA256: strings.Repeat("ab", 32)}); err == nil {
		t.Fatal("pin over http accepted")
	}
	if _, err := New(Options{ServerURL: "https://dash", AgentToken: "ida_bad\r\nX: y"}); err == nil {
		t.Fatal("malformed token accepted")
	}
}

func TestTLSPinning(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"version":"1.0.0","protocol_version":1}`)
	}))
	defer srv.Close()
	pin := endpoint.CertificateFingerprint(srv.Certificate())

	c, err := New(Options{ServerURL: srv.URL, FingerprintSHA256: strings.ToLower(strings.ReplaceAll(pin, ":", ""))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ServerVersion(context.Background()); err != nil {
		t.Fatalf("pinned certificate rejected: %v", err)
	}

	wrong := strings.Repeat("00", 32)
	c, _ = New(Options{ServerURL: srv.URL, FingerprintSHA256: wrong})
	_, err = c.ServerVersion(context.Background())
	var mismatch *endpoint.FingerprintMismatchError
	if !errors.As(err, &mismatch) || mismatch.Got != pin {
		t.Fatalf("wrong pin: %v", err)
	}

	c, _ = New(Options{ServerURL: srv.URL})
	if _, err := c.ServerVersion(context.Background()); err == nil {
		t.Fatal("self-signed certificate accepted without a pin")
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	tests := map[string]time.Duration{
		"":          0,
		"5":         5 * time.Second,
		"-3":        0,
		"abc":       0,
		"999999999": maxRetryAfter,
		now.Add(90 * time.Second).Format(http.TimeFormat): 90 * time.Second,
		now.Add(-time.Minute).Format(http.TimeFormat):     0,
	}
	for in, want := range tests {
		if got := parseRetryAfter(in, now); got != want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}
