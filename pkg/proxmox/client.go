// Package proxmox is a small, read-only Proxmox VE API client shared by the
// InfraDash agent (local node, read-only token) and the server's agentless
// integration (remote cluster). It also turns API data into protocol inventory
// objects (Discover) and live guest rates (RateTracker).
//
// Security properties:
//   - API token authentication only; the secret never appears in errors, logs
//     or fmt output of Client/Options.
//   - https is mandatory (plain http only towards loopback); certificates are
//     either pinned by SHA-256 fingerprint, verified against system roots, or
//     (explicitly) not verified at all.
//   - Redirects are never followed, responses are capped at MaxResponseBytes and
//     every request is bounded by a timeout.
package proxmox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// MaxResponseBytes caps the size of any API response body.
const MaxResponseBytes = 16 << 20

// maxErrorBodyBytes caps how much of an error body is read for its message.
const maxErrorBodyBytes = 64 << 10

// Client talks to one Proxmox VE API endpoint. It is safe for concurrent use.
type Client struct {
	baseURL    string // scheme://host[:port][/prefix], no trailing slash
	authHeader string
	userAgent  string
	redact     redactor
	hc         *http.Client
}

// New validates opts and builds a Client. No request is sent.
func New(opts Options) (*Client, error) {
	base, err := normalizeBaseURL(opts.BaseURL)
	if err != nil {
		return nil, err
	}
	if err := ValidateTokenID(opts.TokenID); err != nil {
		return nil, err
	}
	if err := validateTokenSecret(opts.TokenSecret); err != nil {
		return nil, err
	}
	mode, err := resolveTLSMode(base.Scheme, opts)
	if err != nil {
		return nil, err
	}
	if mode == tlsModePinned {
		// Validated even when HTTPClient is supplied: a typo must never go unnoticed.
		if _, err := ParseFingerprint(opts.FingerprintSHA256); err != nil {
			return nil, err
		}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	userAgent := strings.TrimSpace(opts.UserAgent)
	if userAgent == "" || strings.ContainsAny(userAgent, "\r\n") {
		userAgent = DefaultUserAgent
	}

	hc, err := buildHTTPClient(opts, mode, timeout)
	if err != nil {
		return nil, err
	}
	return &Client{
		baseURL:    base.String(),
		authHeader: "PVEAPIToken=" + opts.TokenID + "=" + opts.TokenSecret,
		userAgent:  userAgent,
		redact:     newRedactor(opts.TokenID, opts.TokenSecret),
		hc:         hc,
	}, nil
}

func buildHTTPClient(opts Options, mode tlsMode, timeout time.Duration) (*http.Client, error) {
	var hc http.Client
	if opts.HTTPClient != nil {
		hc = *opts.HTTPClient // shallow copy: never mutate the caller's client
		if hc.Timeout <= 0 {
			hc.Timeout = timeout
		}
	} else {
		tlsCfg, err := buildTLSConfig(mode, opts.FingerprintSHA256)
		if err != nil {
			return nil, err
		}
		hc = http.Client{Transport: newTransport(tlsCfg, timeout), Timeout: timeout}
	}
	// Never follow redirects: the token would be replayed to another location.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &hc, nil
}

// BaseURL returns the normalized endpoint (without "/api2/json").
func (c *Client) BaseURL() string { return c.baseURL }

// String identifies the client without credentials.
func (c *Client) String() string { return "proxmox.Client(" + c.baseURL + ")" }

// GoString identifies the client without credentials for %#v.
func (c *Client) GoString() string { return c.String() }

// CloseIdleConnections releases pooled connections (call when discarding a
// client that will not be reused).
func (c *Client) CloseIdleConnections() { c.hc.CloseIdleConnections() }

// get performs GET /api2/json<path>, unwraps the {"data": ...} envelope and
// decodes it into out (which may be nil). path must already be escaped.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	target := c.baseURL + apiPrefix + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("proxmox: GET %s: build request: %w", path, err)
	}
	req.Header.Set("Authorization", c.authHeader)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.hc.Do(req)
	if err != nil {
		return c.transportError(path, err)
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.apiError(http.MethodGet, path, resp)
	}
	body, err := readLimited(resp.Body, MaxResponseBytes)
	if err != nil {
		if errors.Is(err, ErrResponseTooLarge) {
			return fmt.Errorf("proxmox: GET %s: %w (limit %d bytes)", path, err, MaxResponseBytes)
		}
		return c.transportError(path, err)
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("proxmox: GET %s: decode response: %w", path, err)
	}
	if out == nil || len(env.Data) == 0 || bytes.Equal(env.Data, []byte("null")) {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("proxmox: GET %s: decode data: %w", path, err)
	}
	return nil
}

// transportError wraps a network/TLS/context error with the API path. Such
// errors never contain headers; the message is still passed through the
// redactor because it is cheap insurance.
func (c *Client) transportError(path string, err error) error {
	msg := c.redact.clean(err.Error())
	return &RequestError{Path: path, msg: msg, cause: err}
}

// apiError builds an APIError from a non-2xx response.
func (c *Client) apiError(method, path string, resp *http.Response) error {
	body, _ := readLimited(resp.Body, maxErrorBodyBytes)
	msg := errorMessage(resp, body)
	return &APIError{
		Method:     method,
		Path:       path,
		StatusCode: resp.StatusCode,
		Message:    c.redact.clean(msg),
	}
}

// errorMessage extracts Proxmox's explanation: the JSON "message"/"errors"
// fields when present, otherwise the custom HTTP reason phrase.
func errorMessage(resp *http.Response, body []byte) string {
	var env struct {
		Message flexString            `json:"message"`
		Errors  map[string]flexString `json:"errors"`
	}
	var parts []string
	if json.Unmarshal(body, &env) == nil {
		if m := strings.TrimSpace(string(env.Message)); m != "" {
			parts = append(parts, m)
		}
		for _, k := range sortedKeys(env.Errors) {
			parts = append(parts, k+": "+strings.TrimSpace(string(env.Errors[k])))
		}
	}
	if len(parts) == 0 {
		reason := strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)))
		if reason != "" && reason != http.StatusText(resp.StatusCode) {
			parts = append(parts, reason)
		}
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		parts = append(parts, "redirects are not followed")
	}
	return strings.Join(parts, "; ")
}

// readLimited reads at most limit bytes and reports ErrResponseTooLarge when
// the body is longer.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return b[:limit], ErrResponseTooLarge
	}
	return b, nil
}

// drainAndClose consumes a bounded remainder so the connection can be reused.
func drainAndClose(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxErrorBodyBytes))
	_ = body.Close()
}
