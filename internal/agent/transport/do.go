package transport

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// maxErrorBodyBytes caps how much of an error body is read for its message.
const maxErrorBodyBytes = 64 << 10

// request describes one API call.
type request struct {
	method  string
	path    string
	body    any  // JSON-encoded and gzip-compressed when non-nil
	auth    bool // send the agent token as a bearer token
	maxBody int  // refuse to send an encoded body larger than this (0 = no limit)
}

// do performs r and decodes a 2xx JSON answer into out (which may be nil).
func (c *Client) do(ctx context.Context, r request, out any) error {
	if r.auth && c.token == "" {
		return errNoToken
	}
	body, err := encodeBody(r.body, r.maxBody)
	if err != nil {
		return fmt.Errorf("%s %s: %w", r.method, r.path, err)
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, c.baseURL+r.path, reader)
	if err != nil {
		return fmt.Errorf("%s %s: %w", r.method, r.path, err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Encoding", "gzip")
	}
	if r.auth {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", r.method, r.path, unwrapURLError(err))
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.apiError(r, resp)
	}
	if out == nil {
		return nil
	}
	data, err := readLimited(resp.Body, MaxResponseBytes)
	if err != nil {
		return fmt.Errorf("%s %s: read response: %w", r.method, r.path, err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s %s: invalid JSON response (is server_url pointing at InfraDash?)", r.method, r.path)
	}
	return nil
}

// encodeBody marshals v as JSON, enforces maxBody on the uncompressed size
// (the server limit applies after decompression) and gzips it.
func encodeBody(v any, maxBody int) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode body: %w", err)
	}
	if maxBody > 0 && len(raw) > maxBody {
		return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrPayloadTooLarge, len(raw), maxBody)
	}
	var buf bytes.Buffer
	buf.Grow(len(raw)/4 + 64)
	zw, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// apiError converts a non-2xx response into a typed error.
func (c *Client) apiError(r request, resp *http.Response) error {
	e := &APIError{Method: r.method, Path: r.path, StatusCode: resp.StatusCode}
	data, _ := readLimited(resp.Body, maxErrorBodyBytes)
	var body protocol.ErrorResponse
	if json.Unmarshal(data, &body) == nil {
		e.Code = sanitizeCode(body.Error.Code)
		e.Message = sanitize(body.Error.Message, maxMessageLen)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		e.Message = "redirects are not followed: check server_url (scheme, host and path prefix)"
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return &RateLimitedError{RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()), Err: e}
	}
	return e
}

// unwrapURLError keeps the cause of a *url.Error: its message repeats the
// full URL, which the caller already prefixes with method and path.
func unwrapURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err
	}
	return err
}

// readLimited reads at most limit bytes and fails beyond.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response larger than %d bytes", limit)
	}
	return data, nil
}

// drainAndClose lets the connection be reused for small leftovers.
func drainAndClose(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 4<<10))
	_ = body.Close()
}
