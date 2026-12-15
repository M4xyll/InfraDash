package monitoring

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	maxRedirects       = 5
	maxBodyScan        = 1 << 20 // keyword search window
	maxResponseHeaders = 64 << 10
	httpUserAgent      = "InfraDash-Monitor/1"
)

// errTooManyRedirects and errBadRedirect are returned by CheckRedirect.
var (
	errTooManyRedirects = fmt.Errorf("stopped after %d redirects", maxRedirects)
	errBadRedirect      = errors.New("redirect target not allowed")
)

// httpChecker performs HTTP(S) checks with dedicated clients (one verifying
// TLS, one not). Nothing is shared with other outbound HTTP of the server:
// no environment proxy (it would bypass the destination guard), no cookie
// jar, no connection reuse between checks.
type httpChecker struct {
	verified   *http.Client
	unverified *http.Client
}

func newHTTPChecker() *httpChecker {
	return &httpChecker{verified: newMonitorClient(true), unverified: newMonitorClient(false)}
}

func newMonitorClient(verifyTLS bool) *http.Client {
	dialer := newGuardedDialer()
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: !verifyTLS}, //nolint:gosec // per-monitor opt-out (verify_tls=false)
		TLSHandshakeTimeout:    15 * time.Second,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: maxResponseHeaders,
		ForceAttemptHTTP2:      true,
	}
	return &http.Client{Transport: tr, CheckRedirect: checkRedirect}
}

// checkRedirect re-validates every hop against the monitor target rules
// (scheme, credentials, forbidden hosts); the dialer guard then checks the
// resolved address.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects {
		return errTooManyRedirects
	}
	if err := checkHTTPURL(req.URL); err != nil {
		return fmt.Errorf("%w: %s %v", errBadRedirect, redactURL(req.URL), err)
	}
	return nil
}

// Check implements checker. Latency is the time until response headers.
func (c *httpChecker) Check(ctx context.Context, spec checkSpec) checkOutcome {
	expected, err := parseExpectedStatus(spec.ExpectedStatus)
	if err != nil {
		return failed("invalid expected status: " + err.Error())
	}
	u, err := validateHTTPTarget(spec.Target)
	if err != nil {
		return failed("invalid target: " + err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, spec.HTTPMethod, u.String(), nil)
	if err != nil {
		return failed("invalid request: " + err.Error())
	}
	req.Header.Set("User-Agent", httpUserAgent)
	req.Header.Set("Accept", "*/*")

	client := c.verified
	if !spec.VerifyTLS {
		client = c.unverified
	}
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return failed(describeHTTPError(err, spec.Timeout))
	}
	defer resp.Body.Close()
	out := checkOutcome{LatencyMS: latencyMS(elapsed)}

	if !expected.Contains(resp.StatusCode) {
		out.Error = fmt.Sprintf("unexpected status %d (expected %s)", resp.StatusCode, spec.ExpectedStatus)
		return out
	}
	if spec.HTTPKeyword != "" && spec.HTTPMethod != http.MethodHead {
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyScan))
		if err != nil && len(body) == 0 {
			out.Error = "reading body: " + describeHTTPError(err, spec.Timeout)
			return out
		}
		if !bytes.Contains(body, []byte(spec.HTTPKeyword)) {
			out.Error = "keyword not found in the first 1 MiB of the response body"
			return out
		}
	}
	out.OK = true
	return out
}

// describeHTTPError unwraps *url.Error (whose text repeats the full URL,
// query string included) into a short message.
func describeHTTPError(err error, timeout time.Duration) string {
	switch {
	case errors.Is(err, errTooManyRedirects):
		return errTooManyRedirects.Error()
	case errors.Is(err, errBadRedirect):
		var ue *url.Error
		if errors.As(err, &ue) {
			return ue.Err.Error()
		}
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return "TLS certificate verification failed: " + certErr.Err.Error()
	}
	return describeNetError(err, timeout)
}

// redactURL renders u without query string and fragment (they may carry
// tokens) for error messages.
func redactURL(u *url.URL) string {
	c := *u
	c.RawQuery, c.Fragment, c.RawFragment, c.User = "", "", "", nil
	return c.String()
}
