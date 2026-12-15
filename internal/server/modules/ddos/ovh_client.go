package ddos

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // imposed by the OVH API signature scheme
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// defaultOVHEndpoints maps the endpoint option to the OVHcloud API v1 base.
func defaultOVHEndpoints() map[string]string {
	return map[string]string{
		"ovh-eu": "https://eu.api.ovh.com/1.0",
		"ovh-ca": "https://ca.api.ovh.com/1.0",
		"ovh-us": "https://api.us.ovhcloud.com/1.0",
	}
}

// ovhClient is a minimal signed client for the OVHcloud API v1.
type ovhClient struct {
	base        string // e.g. https://eu.api.ovh.com/1.0
	appKey      string
	appSecret   string
	consumerKey string
	http        *http.Client
	now         func() time.Time
	delta       time.Duration // server time - local time
}

// ovhSignature computes X-Ovh-Signature:
// "$1$" + sha1_hex(AS+"+"+CK+"+"+METHOD+"+"+FULL_URL+"+"+BODY+"+"+TIMESTAMP).
func ovhSignature(appSecret, consumerKey, method, fullURL, body string, timestamp int64) string {
	sum := sha1.Sum([]byte(strings.Join([]string{
		appSecret, consumerKey, method, fullURL, body, strconv.FormatInt(timestamp, 10),
	}, "+")))
	return "$1$" + hex.EncodeToString(sum[:])
}

// ovhError is a non-2xx answer of the API. Message comes from the API body
// (it never echoes credentials) and is cleaned before display.
type ovhError struct {
	Status  int
	Message string
}

func (e *ovhError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("OVH API error (HTTP %d)", e.Status)
	}
	return fmt.Sprintf("OVH API error (HTTP %d): %s", e.Status, e.Message)
}

// serverTime returns the API clock (GET /auth/time, unauthenticated).
func (c *ovhClient) serverTime(ctx context.Context) (time.Time, error) {
	var ts int64
	if err := c.do(ctx, c.base+"/auth/time", false, &ts); err != nil {
		return time.Time{}, err
	}
	if ts <= 0 {
		return time.Time{}, fmt.Errorf("OVH API returned an invalid time")
	}
	return time.Unix(ts, 0), nil
}

// syncClock measures the offset between the API clock and ours: requests
// whose timestamp is off are rejected by OVH.
func (c *ovhClient) syncClock(ctx context.Context) (time.Duration, error) {
	t, err := c.serverTime(ctx)
	if err != nil {
		return 0, err
	}
	c.delta = t.Sub(c.now()).Truncate(time.Second)
	return c.delta, nil
}

// get performs a signed GET of path (relative to base, already escaped) and
// decodes the JSON response into out.
func (c *ovhClient) get(ctx context.Context, path string, query url.Values, out any) error {
	full := c.base + path
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	return c.do(ctx, full, true, out)
}

func (c *ovhClient) do(ctx context.Context, fullURL string, signed bool, out any) error {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("invalid OVH request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "InfraDash-DDoS/1")
	if signed {
		ts := c.now().Add(c.delta).Unix()
		req.Header.Set("X-Ovh-Application", c.appKey)
		req.Header.Set("X-Ovh-Consumer", c.consumerKey)
		req.Header.Set("X-Ovh-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-Ovh-Signature", ovhSignature(c.appSecret, c.consumerKey, http.MethodGet, fullURL, "", ts))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("OVH API request failed: %s", describeRequestError(err))
	}
	defer resp.Body.Close()
	body, err := readLimited(resp.Body)
	if err != nil {
		return fmt.Errorf("reading the OVH API response failed: %s", describeRequestError(err))
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var apiErr struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &apiErr)
		return &ovhError{Status: resp.StatusCode, Message: cleanText(apiErr.Message, 200)}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("unexpected OVH API response")
	}
	return nil
}

// ipPath builds "/ip/{block}[/...]" with every segment escaped ('/' of the
// CIDR becomes %2F, as the API expects).
func ipPath(block string, rest ...string) string {
	var b strings.Builder
	b.WriteString("/ip/")
	b.WriteString(url.PathEscape(block))
	for _, seg := range rest {
		b.WriteByte('/')
		b.WriteString(url.PathEscape(seg))
	}
	return b.String()
}
