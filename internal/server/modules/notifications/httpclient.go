package notifications

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

const (
	maxResponseBytes = 64 << 10 // response bodies are read up to 64 KiB, then dropped
	maxRedirects     = 3
)

var (
	errBlockedDestination = errors.New("destination address is not allowed (link-local or cloud metadata)")
	errRedirectRefused    = errors.New("redirect to another host or to plain HTTP refused")
	errTooManyRedirects   = errors.New("too many redirects")
)

// dialControl runs after DNS resolution, right before connect: it is the
// only reliable place to refuse forbidden addresses (DNS rebinding included).
func dialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %v", errBlockedDestination, err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || isBlockedIP(ip) {
		return fmt.Errorf("%w: %s", errBlockedDestination, host)
	}
	return nil
}

// checkRedirect follows at most maxRedirects redirects, only to the same
// host and never downgrading to plain HTTP: a receiver must not be able to
// bounce the (possibly signed) request somewhere else.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errTooManyRedirects
	}
	first := via[0].URL
	if !strings.EqualFold(req.URL.Host, first.Host) || (first.Scheme == "https" && req.URL.Scheme != "https") {
		return errRedirectRefused
	}
	return nil
}

// newSafeClient returns the HTTP client used for every notification. It
// deliberately ignores proxy environment variables: through a proxy the
// dialer would only see the proxy's address and the destination checks
// would be bypassed.
func newSafeClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second, Control: dialControl}
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  10 * time.Second,
		ExpectContinueTimeout:  time.Second,
		MaxIdleConns:           16,
		MaxIdleConnsPerHost:    2,
		IdleConnTimeout:        90 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		ForceAttemptHTTP2:      true,
	}
	return &http.Client{Transport: tr, CheckRedirect: checkRedirect}
}
