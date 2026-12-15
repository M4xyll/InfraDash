package monitoring

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/infradash/infradash/internal/server/httpx"
)

// validateConfig checks c and normalises it in place (trimmed name,
// canonical target and expected_status, port cleared for non-tcp types).
// It returns a 422 *httpx.Error listing every invalid field.
func validateConfig(c *monitorConfig) error {
	v := httpx.NewValidator()

	c.Name = strings.TrimSpace(c.Name)
	v.Required("name", c.Name)
	v.MaxLen("name", c.Name, maxNameLen)
	v.NoControlChars("name", c.Name, false)

	if c.AssetID != nil {
		if id, err := uuid.Parse(*c.AssetID); err != nil {
			v.Add("asset_id", "must be a valid UUID")
		} else {
			s := id.String()
			c.AssetID = &s
		}
	}

	v.OneOf("type", c.Type, monitorTypes...)
	validateTarget(v, c)

	v.IntBetween("interval_seconds", c.IntervalSeconds, minInterval, maxInterval)
	v.IntBetween("timeout_ms", c.TimeoutMS, minTimeoutMS, maxTimeoutMS)
	// A check longer than its interval would overlap with the next run.
	v.Check(c.TimeoutMS <= c.IntervalSeconds*1000, "timeout_ms", "must not exceed the interval")
	v.IntBetween("failure_threshold", c.FailureThreshold, minThreshold, maxThreshold)

	c.HTTPMethod = strings.ToUpper(strings.TrimSpace(c.HTTPMethod))
	v.OneOf("http_method", c.HTTPMethod, httpMethods...)
	if set, err := parseExpectedStatus(c.ExpectedStatus); err != nil {
		v.Add("expected_status", err.Error())
	} else {
		c.ExpectedStatus = set.String()
	}
	v.MaxLen("http_keyword", c.HTTPKeyword, maxKeywordLen)
	v.NoControlChars("http_keyword", c.HTTPKeyword, false)
	if c.Type == typeHTTP && c.HTTPMethod == "HEAD" && c.HTTPKeyword != "" {
		v.Add("http_keyword", "cannot be checked with HEAD requests (no response body)")
	}
	return v.Err()
}

// validateTarget validates target and port according to the monitor type.
func validateTarget(v *httpx.Validator, c *monitorConfig) {
	switch c.Type {
	case typeICMP, typeTCP:
		t, err := normalizeHostTarget(c.Target)
		if err != nil {
			v.Add("target", err.Error())
		} else {
			c.Target = t
		}
	case typeHTTP:
		u, err := validateHTTPTarget(c.Target)
		if err != nil {
			v.Add("target", err.Error())
		} else {
			c.Target = u.String()
		}
	}
	if c.Type != typeTCP {
		// The port of an http monitor lives in its URL; icmp has none. Stale
		// values (e.g. after switching type in a form) are dropped.
		c.Port = nil
		return
	}
	switch {
	case c.Port == nil:
		v.Add("port", "is required for tcp monitors")
	case *c.Port < 1 || *c.Port > 65535:
		v.Add("port", fmt.Sprintf("must be between %d and %d", 1, 65535))
	}
}
