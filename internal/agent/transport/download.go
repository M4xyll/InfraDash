package transport

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Download streams the file at url (usually the server's public download
// route) into w, refusing bodies larger than max bytes. It reuses the
// client's TLS settings, timeout and no-redirect rule; no agent credential is
// ever sent: the download route is public by design.
func (c *Client) Download(ctx context.Context, url string, max int64, w io.Writer) error {
	path := pathOf(url)
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("GET %s: %w", path, err)
	}
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", path, unwrapURLError(err))
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		e := &APIError{Method: http.MethodGet, Path: path, StatusCode: resp.StatusCode}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			e.Message = "redirects are not followed: check the download URL host"
		}
		return e
	}
	if resp.ContentLength > max {
		return fmt.Errorf("GET %s: %w: %d bytes, limit %d", path, ErrPayloadTooLarge, resp.ContentLength, max)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, max+1))
	if err != nil {
		return fmt.Errorf("GET %s: read response: %w", path, err)
	}
	if n > max {
		return fmt.Errorf("GET %s: %w: %d bytes, limit %d", path, ErrPayloadTooLarge, n, max)
	}
	return nil
}

// pathOf trims a URL to scheme://host/path: error messages must never echo a
// query string (it can carry secrets in other setups).
func pathOf(raw string) string {
	path, _, _ := strings.Cut(raw, "?")
	return path
}
