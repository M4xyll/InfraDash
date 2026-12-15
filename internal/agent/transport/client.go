// Package transport is the agent's HTTP client towards the InfraDash server
// (agent-protocol.md §1). It enforces the agent security rules: https only
// unless explicitly allowed, optional leaf-certificate pinning, no redirects
// (the bearer token would be replayed elsewhere), bounded response sizes,
// timeouts on every request and gzip-compressed request bodies. Server errors
// are mapped to typed errors the runner acts upon.
package transport

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/endpoint"
)

// Defaults and limits.
const (
	// DefaultTimeout bounds every request when Options.Timeout is zero.
	DefaultTimeout = 20 * time.Second
	// MaxResponseBytes caps any response body (the agent API answers are tiny).
	MaxResponseBytes = 1 << 20
	// PathVersion is the public version endpoint (agent-protocol.md §1).
	PathVersion = "/api/agent/v1/version"
)

// Options configures a Client.
type Options struct {
	// ServerURL is the server base URL (https://…, or http://… with InsecureHTTP).
	ServerURL string
	// AgentToken is the "ida_…" secret sent as a bearer token by Report. It
	// may be empty for Enroll and ServerVersion.
	AgentToken string
	// FingerprintSHA256 optionally pins the server leaf certificate.
	FingerprintSHA256 string
	// InsecureHTTP allows a plain http:// ServerURL.
	InsecureHTTP bool
	// UserAgent is sent with every request ("infradash-agent/<version>").
	UserAgent string
	// Timeout bounds each request (default DefaultTimeout).
	Timeout time.Duration
	// HTTPClient replaces the internal client (tests). Its transport is used
	// as-is (TLS options are not applied); redirects stay disabled.
	HTTPClient *http.Client
}

// Client talks to one InfraDash server. It is safe for concurrent use.
type Client struct {
	baseURL   string
	token     string
	userAgent string
	timeout   time.Duration
	hc        *http.Client
}

// New validates opts and builds a Client. No request is sent.
func New(opts Options) (*Client, error) {
	base, err := endpoint.NormalizeServerURL(opts.ServerURL, opts.InsecureHTTP)
	if err != nil {
		return nil, err
	}
	pin := strings.TrimSpace(opts.FingerprintSHA256)
	if pin != "" && endpoint.IsHTTP(base) {
		return nil, fmt.Errorf("%w: a TLS fingerprint cannot be used with plain http://", endpoint.ErrInvalid)
	}
	if opts.AgentToken != "" {
		if err := config.ValidateAgentToken(opts.AgentToken); err != nil {
			return nil, err
		}
	}
	userAgent := strings.TrimSpace(opts.UserAgent)
	if userAgent == "" || strings.ContainsAny(userAgent, "\r\n") {
		userAgent = "infradash-agent"
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	var hc http.Client
	if opts.HTTPClient != nil {
		hc = *opts.HTTPClient // shallow copy: never mutate the caller's client
	} else {
		tlsCfg, err := endpoint.TLSConfig(pin)
		if err != nil {
			return nil, err
		}
		hc.Transport = newTransport(tlsCfg, timeout)
	}
	if hc.Timeout <= 0 || hc.Timeout > timeout {
		hc.Timeout = timeout
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &Client{baseURL: base, token: opts.AgentToken, userAgent: userAgent, timeout: timeout, hc: &hc}, nil
}

// newTransport builds a dedicated transport so settings never leak to or from
// http.DefaultTransport. Compression is handled explicitly by the client.
func newTransport(tlsCfg *tls.Config, timeout time.Duration) *http.Transport {
	dialer := &net.Dialer{Timeout: min(timeout, 10*time.Second), KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   min(timeout, 10*time.Second),
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
		MaxIdleConns:          2,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
	}
}

// ServerURL returns the normalized base URL.
func (c *Client) ServerURL() string { return c.baseURL }

// String identifies the client without credentials.
func (c *Client) String() string { return "transport.Client(" + c.baseURL + ")" }

// CloseIdleConnections releases pooled connections.
func (c *Client) CloseIdleConnections() { c.hc.CloseIdleConnections() }

// errNoToken is returned by Report on a client built without a token.
var errNoToken = errors.New("transport: no agent token configured")
