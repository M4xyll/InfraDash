package monitoring

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func httpSpec(target string) checkSpec {
	return checkSpec{Type: typeHTTP, Target: target, Timeout: 3 * time.Second,
		HTTPMethod: "GET", ExpectedStatus: "200-399", VerifyTLS: true}
}

func runCheck(spec checkSpec) checkOutcome {
	return defaultCheckers().run(context.Background(), spec)
}

func TestHTTPChecker(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "service healthy") })
	mux.HandleFunc("/fail", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	mux.HandleFunc("/created", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", maxBodyScan)))
		_, _ = w.Write([]byte("needle"))
	})
	mux.HandleFunc("/method", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("User-Agent") != httpUserAgent {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		fmt.Fprint(w, "posted")
	})
	mux.HandleFunc("/redirect/", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/redirect/"))
		if n <= 0 {
			fmt.Fprint(w, "landed")
			return
		}
		http.Redirect(w, r, "/redirect/"+strconv.Itoa(n-1), http.StatusFound)
	})
	mux.HandleFunc("/to-metadata", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	})
	mux.HandleFunc("/to-creds", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://user:pw@example.com/", http.StatusFound)
	})
	mux.HandleFunc("/to-ftp", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "ftp://example.com/", http.StatusFound)
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cases := []struct {
		name    string
		spec    func(checkSpec) checkSpec
		ok      bool
		errPart string
	}{
		{"ok", func(s checkSpec) checkSpec { s.Target += "/ok"; return s }, true, ""},
		{"status mismatch", func(s checkSpec) checkSpec { s.Target += "/fail"; return s }, false, "unexpected status 503"},
		{"expected 503", func(s checkSpec) checkSpec { s.Target += "/fail"; s.ExpectedStatus = "503"; return s }, true, ""},
		{"exact list", func(s checkSpec) checkSpec { s.Target += "/created"; s.ExpectedStatus = "200,204"; return s }, false, "expected 200,204"},
		{"list match", func(s checkSpec) checkSpec { s.Target += "/created"; s.ExpectedStatus = "200,201-202"; return s }, true, ""},
		{"keyword found", func(s checkSpec) checkSpec { s.Target += "/ok"; s.HTTPKeyword = "healthy"; return s }, true, ""},
		{"keyword missing", func(s checkSpec) checkSpec { s.Target += "/ok"; s.HTTPKeyword = "degraded"; return s }, false, "keyword not found"},
		{"keyword beyond 1 MiB", func(s checkSpec) checkSpec { s.Target += "/big"; s.HTTPKeyword = "needle"; return s }, false, "keyword not found"},
		{"head ignores keyword", func(s checkSpec) checkSpec { s.Target += "/ok"; s.HTTPMethod = "HEAD"; s.HTTPKeyword = "x"; return s }, true, ""},
		{"post", func(s checkSpec) checkSpec {
			s.Target += "/method"
			s.HTTPMethod = "POST"
			s.HTTPKeyword = "posted"
			return s
		}, true, ""},
		{"5 redirects ok", func(s checkSpec) checkSpec { s.Target += "/redirect/5"; s.HTTPKeyword = "landed"; return s }, true, ""},
		{"6 redirects", func(s checkSpec) checkSpec { s.Target += "/redirect/6"; return s }, false, "stopped after 5 redirects"},
		{"redirect to metadata", func(s checkSpec) checkSpec { s.Target += "/to-metadata"; return s }, false, "redirect target not allowed"},
		{"redirect with credentials", func(s checkSpec) checkSpec { s.Target += "/to-creds"; return s }, false, "credentials"},
		{"redirect to ftp", func(s checkSpec) checkSpec { s.Target += "/to-ftp"; return s }, false, "redirect target not allowed"},
		{"timeout", func(s checkSpec) checkSpec { s.Target += "/slow"; s.Timeout = 200 * time.Millisecond; return s }, false, "timeout after 200 ms"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := runCheck(tc.spec(httpSpec(srv.URL)))
			if out.OK != tc.ok {
				t.Fatalf("ok=%v, want %v (error %q)", out.OK, tc.ok, out.Error)
			}
			if tc.errPart != "" && !strings.Contains(out.Error, tc.errPart) {
				t.Fatalf("error %q does not contain %q", out.Error, tc.errPart)
			}
			if tc.ok && (out.LatencyMS == nil || *out.LatencyMS < 0) {
				t.Fatalf("missing latency: %+v", out)
			}
		})
	}
}

func TestHTTPCheckerTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "secure") }))
	defer srv.Close()
	spec := httpSpec(srv.URL)
	if out := runCheck(spec); out.OK || !strings.Contains(out.Error, "certificate") {
		t.Fatalf("self-signed certificate must fail with verify_tls: %+v", out)
	}
	spec.VerifyTLS = false
	spec.HTTPKeyword = "secure"
	if out := runCheck(spec); !out.OK {
		t.Fatalf("verify_tls=false should accept the certificate: %+v", out)
	}
}

func TestHTTPCheckerRefusesBlockedDestination(t *testing.T) {
	out := runCheck(httpSpec("http://169.254.169.254/latest/meta-data/"))
	if out.OK || !strings.Contains(out.Error, "not allowed") {
		t.Fatalf("metadata URL must be refused: %+v", out)
	}
	// A hostname resolving to a link-local address is stopped by the dialer
	// guard after DNS resolution.
	c := newHTTPChecker()
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/", nil)
	tr := c.verified.Transport.(*http.Transport)
	if _, err := tr.DialContext(req.Context(), "tcp", "169.254.10.10:80"); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("dialer guard did not refuse a link-local destination: %v", err)
	}
	if tr.Proxy != nil {
		t.Fatal("the monitor client must not use environment proxies")
	}
}

func TestTCPChecker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	spec := checkSpec{Type: typeTCP, Target: "127.0.0.1", Port: &port, Timeout: 2 * time.Second}
	if out := runCheck(spec); !out.OK || out.LatencyMS == nil {
		t.Fatalf("open port: %+v", out)
	}
	_ = ln.Close()
	if out := runCheck(spec); out.OK || out.Error == "" {
		t.Fatalf("closed port: %+v", out)
	}
	blocked := 80
	out := runCheck(checkSpec{Type: typeTCP, Target: "169.254.169.254", Port: &blocked, Timeout: time.Second})
	if out.OK || !strings.Contains(out.Error, "not allowed") {
		t.Fatalf("metadata destination: %+v", out)
	}
}

func TestICMPChecker(t *testing.T) {
	out := runCheck(checkSpec{Type: typeICMP, Target: "127.0.0.1", Timeout: 2 * time.Second})
	if strings.Contains(out.Error, "ICMP not permitted") {
		if !strings.Contains(out.Error, "NET_RAW") || !strings.Contains(out.Error, "ping_group_range") {
			t.Fatalf("permission error must explain the fix: %q", out.Error)
		}
		t.Skip("ICMP sockets not permitted on this host")
	}
	if !out.OK || out.LatencyMS == nil {
		t.Fatalf("ping loopback: %+v", out)
	}
	blocked := runCheck(checkSpec{Type: typeICMP, Target: "169.254.169.254", Timeout: time.Second})
	if blocked.OK || !strings.Contains(blocked.Error, "not allowed") {
		t.Fatalf("metadata destination: %+v", blocked)
	}
}

func TestUnsupportedType(t *testing.T) {
	if out := runCheck(checkSpec{Type: "dns", Timeout: time.Second}); out.OK || out.Error == "" {
		t.Fatalf("unexpected %+v", out)
	}
}
