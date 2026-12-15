package steps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// PathVersion is the public endpoint returning the server version.
const PathVersion = "/api/agent/v1/version"

// MaxClockSkew is the skew above which the installer warns (agent-protocol §8).
const MaxClockSkew = 2 * time.Minute

// ServerInfo is the result of probing the InfraDash server.
type ServerInfo struct {
	Version         string        `json:"version"`
	ProtocolVersion int           `json:"protocol_version"`
	Latency         time.Duration `json:"-"`
	// ClockSkew is server time minus local time (0 when the Date header is
	// missing). Positive means the local clock is behind.
	ClockSkew time.Duration `json:"-"`
	HasDate   bool          `json:"-"`
}

// SkewTooLarge reports whether the clock difference deserves a warning.
func (s ServerInfo) SkewTooLarge() bool {
	return s.HasDate && (s.ClockSkew > MaxClockSkew || s.ClockSkew < -MaxClockSkew)
}

// ClockSkew computes server time minus local time from an HTTP Date header.
// The local reference is the midpoint of the request to cancel latency.
func ClockSkew(dateHeader string, sent, received time.Time) (time.Duration, bool) {
	if dateHeader == "" {
		return 0, false
	}
	serverTime, err := http.ParseTime(dateHeader)
	if err != nil {
		return 0, false
	}
	mid := sent.Add(received.Sub(sent) / 2)
	// The Date header has a one-second resolution: ignore sub-second noise.
	return serverTime.Sub(mid).Truncate(time.Second), true
}

// ProbeServer calls GET /api/agent/v1/version and measures latency and skew.
func ProbeServer(ctx context.Context, sys *System, opts Options) (ServerInfo, error) {
	client, err := newHTTPClient(sys, opts)
	if err != nil {
		return ServerInfo{}, err
	}
	return probeServer(ctx, sys, client, opts.ServerURL)
}

func probeServer(ctx context.Context, sys *System, client *http.Client, base string) (ServerInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+PathVersion, nil)
	if err != nil {
		return ServerInfo{}, err
	}
	req.Header.Set("Accept", "application/json")
	sent := sys.Clock.Now()
	resp, err := client.Do(req)
	if err != nil {
		return ServerInfo{}, networkError(base, err)
	}
	defer resp.Body.Close()
	received := sys.Clock.Now()
	if resp.StatusCode != http.StatusOK {
		return ServerInfo{}, Hintf("Check that --server points to the InfraDash dashboard URL (the same one you open in your browser).",
			"server answered %s to %s", resp.Status, PathVersion)
	}
	var info ServerInfo
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return ServerInfo{}, networkError(base, err)
	}
	if err := json.Unmarshal(body, &info); err != nil || info.Version == "" {
		return ServerInfo{}, Hintf("Check that --server points to an InfraDash server.",
			"unexpected response from %s (not an InfraDash server?)", base+PathVersion)
	}
	info.Latency = received.Sub(sent)
	info.ClockSkew, info.HasDate = ClockSkew(resp.Header.Get("Date"), sent, received)
	return info, nil
}

// networkError maps transport failures to actionable hints.
func networkError(base string, err error) error {
	host := base
	if u, perr := url.Parse(base); perr == nil {
		host = u.Host
	}
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, errFingerprintMismatch):
		return WithHint(err, "The certificate presented by the server changed or --tls-fingerprint is wrong. Copy the fingerprint again from the dashboard (Settings → Agents).")
	case errors.As(err, &dnsErr):
		return WithHint(fmt.Errorf("cannot resolve %s", host), "Check the server URL and this host's DNS configuration (/etc/resolv.conf).")
	case strings.Contains(err.Error(), "certificate"):
		return WithHint(fmt.Errorf("TLS verification failed for %s: %w", host, err),
			"Use a certificate signed by a trusted CA, or pin the self-signed certificate with --tls-fingerprint.")
	case strings.Contains(err.Error(), "connection refused"):
		return WithHint(fmt.Errorf("connection refused by %s", host), "Check that the server is running and that the port is correct.")
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "timeout"):
		return WithHint(fmt.Errorf("timed out connecting to %s", host), "Check firewalls and routing: this host must reach the dashboard over HTTPS (outbound only).")
	}
	return WithHint(fmt.Errorf("cannot reach %s: %w", host, err), "Check the server URL and this host's network connectivity.")
}
