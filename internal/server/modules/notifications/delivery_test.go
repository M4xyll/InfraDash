package notifications

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// testSender returns a sender whose sleeps are recorded instead of waited.
func testSender() (*sender, *[]time.Duration) {
	s := newSender("test")
	s.timeout = 2 * time.Second
	var mu sync.Mutex
	waits := []time.Duration{}
	s.sleep = func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		waits = append(waits, d)
		mu.Unlock()
		return ctx.Err()
	}
	return s, &waits
}

func webhookTo(u string) *runtimeChannel {
	return &runtimeChannel{ID: "c1", Type: TypeWebhook, Secrets: map[string]string{keyURL: u}, Config: map[string]any{}}
}

func TestSendRetriesServerErrorsWithBackoff(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("headers %v", r.Header)
		}
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	s, waits := testSender()
	if err := s.send(context.Background(), webhookTo(srv.URL+"/hook"), testMessage("ops", instNoURL, testAt), instNoURL, 3); err != nil {
		t.Fatalf("third attempt should succeed: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls %d", calls.Load())
	}
	if len(*waits) != 2 || (*waits)[0] != time.Second || (*waits)[1] != 2*time.Second {
		t.Fatalf("exponential backoff, got %v", *waits)
	}
}

func TestSendGivesUpAfterAttempts(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "internal secret page")
	}))
	defer srv.Close()
	s, _ := testSender()
	err := s.send(context.Background(), webhookTo(srv.URL+"/hook/TOKEN123"), testMessage("ops", instNoURL, testAt), instNoURL, 3)
	if err == nil || calls.Load() != 3 {
		t.Fatalf("err=%v calls=%d", err, calls.Load())
	}
	if !strings.HasPrefix(err.Error(), "HTTP 503 from 127.0.0.1") {
		t.Fatalf("message %q", err)
	}
	if strings.Contains(err.Error(), "TOKEN123") || strings.Contains(err.Error(), "secret page") {
		t.Fatalf("error leaks URL or body: %q", err)
	}
}

func TestSendDoesNotRetryClientErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	s, waits := testSender()
	err := s.send(context.Background(), webhookTo(srv.URL), testMessage("ops", instNoURL, testAt), instNoURL, 3)
	if err == nil || calls.Load() != 1 || len(*waits) != 0 {
		t.Fatalf("err=%v calls=%d waits=%v", err, calls.Load(), *waits)
	}
}

func TestSendHonoursRetryAfter(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	s, waits := testSender()
	if err := s.send(context.Background(), webhookTo(srv.URL), testMessage("ops", instNoURL, testAt), instNoURL, 3); err != nil {
		t.Fatal(err)
	}
	if len(*waits) != 1 || (*waits)[0] != 7*time.Second {
		t.Fatalf("waits %v", *waits)
	}

	// A Retry-After beyond 60 s is not waited for.
	calls.Store(0)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv2.Close()
	s, waits = testSender()
	err := s.send(context.Background(), webhookTo(srv2.URL), testMessage("ops", instNoURL, testAt), instNoURL, 3)
	if err == nil || calls.Load() != 1 || len(*waits) != 0 || !strings.Contains(err.Error(), "rate limited for 1 h") {
		t.Fatalf("err=%v calls=%d waits=%v", err, calls.Load(), *waits)
	}
}

func TestBodyRetryAfter(t *testing.T) {
	cases := map[string]time.Duration{
		`{"message":"You are being rate limited.","retry_after":1.5,"global":false}`:                                    1500 * time.Millisecond,
		`{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 5","parameters":{"retry_after":5}}`: 5 * time.Second,
		`not json`: 0,
		`{}`:       0,
	}
	for in, want := range cases {
		if got := bodyRetryAfter([]byte(in)); got != want {
			t.Errorf("bodyRetryAfter(%s) = %v, want %v", in, got, want)
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := map[string]time.Duration{
		"":                              0,
		"5":                             5 * time.Second,
		"0.5":                           500 * time.Millisecond,
		"-3":                            0,
		"Thu, 01 Jan 2026 00:00:30 GMT": 30 * time.Second,
		"garbage":                       0,
	}
	for in, want := range cases {
		if got := parseRetryAfter(in, now); got != want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSendTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	s, _ := testSender()
	s.timeout = 100 * time.Millisecond
	start := time.Now()
	err := s.send(context.Background(), webhookTo(srv.URL), testMessage("ops", instNoURL, testAt), instNoURL, 1)
	if err == nil || !strings.Contains(err.Error(), "timed out") || time.Since(start) > 2*time.Second {
		t.Fatalf("err=%v after %v", err, time.Since(start))
	}
	if de := err.(*deliveryError); !de.retryable {
		t.Fatal("timeouts are retryable")
	}
}

func TestSafeClientBlocksMetadataAndForeignRedirects(t *testing.T) {
	s, _ := testSender()
	// Dialing is refused before any packet is sent.
	err := s.send(context.Background(), webhookTo("http://169.254.169.254/latest/meta-data/"), testMessage("ops", instNoURL, testAt), instNoURL, 3)
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("metadata address: %v", err)
	}
	if err.(*deliveryError).retryable {
		t.Fatal("blocked destinations are not retried")
	}

	var other atomic.Int32
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { other.Add(1) }))
	defer foreign.Close()
	// Same IP, different port: a different host for the redirect policy.
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, foreign.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	err = s.send(context.Background(), webhookTo(redirect.URL), testMessage("ops", instNoURL, testAt), instNoURL, 1)
	if err == nil || !strings.Contains(err.Error(), "redirect") || other.Load() != 0 {
		t.Fatalf("redirect: err=%v foreign calls=%d", err, other.Load())
	}

	// Same-host redirects are followed.
	var mux http.ServeMux
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusPermanentRedirect)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	same := httptest.NewServer(&mux)
	defer same.Close()
	if err := s.send(context.Background(), webhookTo(same.URL+"/old"), testMessage("ops", instNoURL, testAt), instNoURL, 1); err != nil {
		t.Fatalf("same-host redirect: %v", err)
	}
}

func TestSendReadsAtMost64KiB(t *testing.T) {
	var written atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		chunk := []byte(strings.Repeat("x", 32<<10))
		for i := 0; i < 1024; i++ { // 32 MiB if fully read
			n, err := w.Write(chunk)
			written.Add(int64(n))
			if err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	s, _ := testSender()
	if err := s.send(context.Background(), webhookTo(srv.URL), testMessage("ops", instNoURL, testAt), instNoURL, 1); err != nil {
		t.Fatal(err)
	}
	if written.Load() >= 32<<20 {
		t.Fatal("the client must stop reading the response early")
	}
}

func TestAPIErrorDetails(t *testing.T) {
	if got := apiErrorDetail("api.telegram.org", []byte(`{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)); got != "Bad Request: chat not found" {
		t.Fatalf("telegram %q", got)
	}
	if got := apiErrorDetail("discord.com", []byte(`{"message": "Unknown Webhook", "code": 10015}`)); got != "Unknown Webhook" {
		t.Fatalf("discord %q", got)
	}
	if got := apiErrorDetail("hooks.slack.com", []byte("no_service\n")); got != "no_service" {
		t.Fatalf("slack %q", got)
	}
	if got := apiErrorDetail("intranet.local", []byte("admin password is hunter2")); got != "" {
		t.Fatalf("generic webhook bodies must never be echoed, got %q", got)
	}
}
