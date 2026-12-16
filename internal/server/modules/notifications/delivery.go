package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Delivery defaults.
const (
	deliveryAttempts = 3
	attemptTimeout   = 10 * time.Second
	backoffBase      = time.Second
	maxRetryAfter    = 60 * time.Second
	maxErrorLength   = 300
)

// deliveryError is a delivery failure whose message is safe to store in
// last_error and to return to clients: it never contains the target URL
// (which embeds webhook tokens) nor arbitrary response bodies.
type deliveryError struct {
	msg       string
	retryable bool
	wait      time.Duration // server-requested delay (429 Retry-After)
}

func (e *deliveryError) Error() string { return e.msg }

// sender renders and delivers messages with retries.
type sender struct {
	client      *http.Client
	userAgent   string
	telegramAPI string
	timeout     time.Duration
	backoff     time.Duration
	maxWait     time.Duration
	now         func() time.Time
	sleep       func(ctx context.Context, d time.Duration) error
}

func newSender(version string) *sender {
	return &sender{
		client:      newSafeClient(),
		userAgent:   "InfraDash/" + orFallback(version, "dev") + " (notifications)",
		telegramAPI: defaultTelegramAPI,
		timeout:     attemptTimeout,
		backoff:     backoffBase,
		maxWait:     maxRetryAfter,
		now:         time.Now,
		sleep:       sleepCtx,
	}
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

// send delivers msg to ch in up to attempts tries, with exponential backoff
// (1 s, 2 s...) on network errors, timeouts, 408 and 5xx, and honouring 429
// Retry-After up to maxWait (a longer requested delay is not retried). The
// returned error, if any, is a *deliveryError.
func (s *sender) send(ctx context.Context, ch *runtimeChannel, msg *Message, inst instanceInfo, attempts int) error {
	if ch.Type == TypeEmail {
		return s.deliverEmail(ctx, ch, msg, inst, attempts)
	}
	out, err := buildRequest(ch, msg, inst, s.telegramAPI)
	if err != nil {
		return &deliveryError{msg: err.Error()}
	}
	var last *deliveryError
	for attempt := 1; attempt <= attempts; attempt++ {
		last = s.attempt(ctx, &out)
		if last == nil {
			return nil
		}
		if !last.retryable || attempt == attempts || ctx.Err() != nil {
			break
		}
		wait := s.backoff << (attempt - 1)
		if last.wait > 0 {
			wait = last.wait
		}
		if err := s.sleep(ctx, wait); err != nil {
			break
		}
	}
	return last
}

// attempt performs one HTTP request.
func (s *sender) attempt(ctx context.Context, out *outbound) *deliveryError {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, out.URL, bytes.NewReader(out.Body))
	if err != nil {
		return &deliveryError{msg: "the channel URL is invalid"}
	}
	req.Header = out.Header.Clone()
	req.Header.Set("User-Agent", s.userAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return s.transportError(out.Host, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	e := &deliveryError{msg: fmt.Sprintf("HTTP %d from %s", resp.StatusCode, out.Host)}
	if detail := apiErrorDetail(out.Host, body); detail != "" {
		e.msg += ": " + detail
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		wait := parseRetryAfter(resp.Header.Get("Retry-After"), s.now())
		if wait == 0 {
			wait = bodyRetryAfter(body)
		}
		e.retryable = wait <= s.maxWait
		e.wait = wait
		if !e.retryable {
			e.msg += fmt.Sprintf(" (rate limited for %s)", formatDuration(wait))
		}
	case resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode >= 500:
		e.retryable = true
	}
	e.msg = truncate(e.msg, maxErrorLength)
	return e
}

// transportError describes a failed request without the URL (url.Error
// embeds it, credentials included).
func (s *sender) transportError(host string, err error) *deliveryError {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, errBlockedDestination):
		return &deliveryError{msg: "connection to " + host + " refused: " + errBlockedDestination.Error()}
	case errors.Is(err, errRedirectRefused), errors.Is(err, errTooManyRedirects):
		return &deliveryError{msg: "request to " + host + " failed: " + err.Error()}
	case errors.Is(err, context.DeadlineExceeded):
		return &deliveryError{msg: "request to " + host + " timed out after " + formatDuration(s.timeout), retryable: true}
	case errors.Is(err, context.Canceled):
		return &deliveryError{msg: "request to " + host + " was cancelled"}
	case errors.As(err, &dnsErr):
		return &deliveryError{msg: "cannot resolve " + host, retryable: !dnsErr.IsNotFound}
	}
	return &deliveryError{msg: truncate("connection to "+host+" failed: "+err.Error(), maxErrorLength), retryable: true}
}

// parseRetryAfter reads a Retry-After header (seconds or HTTP date).
func parseRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.ParseFloat(v, 64); err == nil {
		if secs <= 0 {
			return 0
		}
		if secs > 86400 {
			secs = 86400
		}
		return time.Duration(secs * float64(time.Second))
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// bodyRetryAfter reads the delay some APIs put in 429 bodies instead of (or
// besides) the header: Discord {"retry_after": 1.5}, Telegram
// {"parameters": {"retry_after": 5}}.
func bodyRetryAfter(body []byte) time.Duration {
	var r struct {
		RetryAfter float64 `json:"retry_after"`
		Parameters struct {
			RetryAfter float64 `json:"retry_after"`
		} `json:"parameters"`
	}
	if json.Unmarshal(body, &r) != nil {
		return 0
	}
	secs := r.RetryAfter
	if secs <= 0 {
		secs = r.Parameters.RetryAfter
	}
	if secs <= 0 {
		return 0
	}
	return parseRetryAfter(strconv.FormatFloat(secs, 'f', -1, 64), time.Time{})
}

// apiErrorDetail extracts a short error description from the known chat
// APIs. Generic webhook responses are never echoed: they may come from an
// internal service and must not leak through last_error.
func apiErrorDetail(host string, body []byte) string {
	host = strings.ToLower(host)
	switch {
	case host == "api.telegram.org":
		var r struct {
			Description string `json:"description"`
		}
		if json.Unmarshal(body, &r) == nil {
			return cleanDetail(r.Description)
		}
	case discordHosts[host]:
		var r struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &r) == nil {
			return cleanDetail(r.Message)
		}
	case host == "hooks.slack.com":
		return cleanDetail(string(body)) // short codes such as "invalid_token"
	}
	return ""
}

// cleanDetail keeps a short, printable, single-line excerpt.
func cleanDetail(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
	return truncate(strings.TrimSpace(s), 120)
}
