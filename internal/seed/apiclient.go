package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client is a REST client for /api/v1 authenticated by a session cookie,
// sending the CSRF token on unsafe methods like the web UI does.
type Client struct {
	base   string // scheme://host[:port], no trailing slash
	hc     *http.Client
	csrf   string
	logf   func(format string, args ...any)
	agent  string
	maxTry int
}

// APIError is a non-2xx answer of the API.
type APIError struct {
	Method, Path string
	Status       int
	Code         string
	Message      string
	Details      map[string]string
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("%s %s: HTTP %d %s: %s", e.Method, e.Path, e.Status, e.Code, e.Message)
	if len(e.Details) > 0 {
		b, _ := json.Marshal(e.Details)
		msg += " " + string(b)
	}
	return msg
}

// IsStatus reports whether err is an APIError with the given HTTP status.
func IsStatus(err error, status int) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == status
}

// NewClient validates the server URL. Plain http is only accepted for
// loopback hosts unless insecureHTTP is set: the seeder sends a password.
func NewClient(server string, insecureHTTP bool, logf func(string, ...any)) (*Client, error) {
	base, err := NormalizeServerURL(server, insecureHTTP)
	if err != nil {
		return nil, err
	}
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{
		Jar:     jar,
		Timeout: 60 * time.Second,
		// Never follow redirects: the session cookie must not leave the server.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Client{base: base, hc: hc, logf: logf, agent: "infradash-seed", maxTry: 6}, nil
}

// NormalizeServerURL returns scheme://host[:port] of a server URL.
func NormalizeServerURL(server string, insecureHTTP bool) (string, error) {
	u, err := url.Parse(strings.TrimSpace(server))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("invalid server URL %q: want http(s)://host[:port]", server)
	}
	if u.Scheme == "http" && !insecureHTTP && !isLoopbackHost(u.Hostname()) {
		return "", fmt.Errorf("refusing plain http to %s: use https or pass --insecure-http", u.Host)
	}
	return u.Scheme + "://" + u.Host, nil
}

func isLoopbackHost(h string) bool {
	return h == "localhost" || strings.HasPrefix(h, "127.") || h == "::1"
}

// BaseURL returns the server base URL.
func (c *Client) BaseURL() string { return c.base }

// apiPath prefixes relative API paths with /api/v1.
func apiPath(path string) string {
	if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/healthz") {
		return path
	}
	return "/api/v1" + path
}

// Do sends a JSON request and decodes a JSON answer into out (when not
// nil). 429 answers are retried after Retry-After.
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	full := apiPath(path)
	for attempt := 1; ; attempt++ {
		resp, err := c.send(ctx, method, full, body)
		if err != nil {
			return fmt.Errorf("%s %s: %w", method, full, err)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("%s %s: read body: %w", method, full, err)
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < c.maxTry {
			wait := retryAfter(resp.Header.Get("Retry-After"))
			c.logf("rate limited on %s %s, waiting %s", method, full, wait)
			if err := sleepCtx(ctx, wait); err != nil {
				return err
			}
			continue
		}
		if resp.StatusCode >= 300 {
			return decodeAPIError(method, full, resp.StatusCode, data)
		}
		if out == nil || len(data) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("%s %s: decode answer: %w", method, full, err)
		}
		return nil
	}
}

func (c *Client) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.agent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet && method != http.MethodHead && c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	return c.hc.Do(req)
}

func decodeAPIError(method, path string, status int, data []byte) error {
	var env struct {
		Error struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &env)
	msg := env.Error.Message
	if msg == "" {
		msg = strings.TrimSpace(string(data))
		if len(msg) > 200 {
			msg = msg[:200]
		}
	}
	return &APIError{Method: method, Path: path, Status: status, Code: env.Error.Code, Message: msg, Details: env.Error.Details}
}

// retryAfter parses Retry-After seconds (default 5 s, at most 70 s).
func retryAfter(v string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 5 * time.Second
	}
	return time.Duration(min(n, 70)) * time.Second
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// listPage is the List<T> envelope.
type listPage[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

// ListAll fetches every page of a List<T> endpoint. path may carry a query.
func ListAll[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	var out []T
	for offset := 0; ; {
		var page listPage[T]
		if err := c.Do(ctx, http.MethodGet, fmt.Sprintf("%s%slimit=500&offset=%d", path, sep, offset), nil, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Items...)
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			return out, nil
		}
	}
}

// Items fetches a non-paginated { items: T[] } endpoint.
func Items[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	var page listPage[T]
	if err := c.Do(ctx, http.MethodGet, path, nil, &page); err != nil {
		return nil, err
	}
	return page.Items, nil
}
