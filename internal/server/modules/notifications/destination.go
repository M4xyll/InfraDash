package notifications

import (
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// Outbound destination rules. Notification URLs are chosen by operators, so
// private and loopback receivers are legitimate (self-hosted n8n, Gotify...),
// but link-local and cloud-metadata endpoints are never: a webhook pointed at
// 169.254.169.254 would turn the server into a credential-stealing proxy. The
// same predicate guards the dialer, so DNS answers are checked too.

const maxURLLength = 2048

var (
	// metadataAddrs are cloud metadata endpoints outside the link-local ranges.
	metadataAddrs = []netip.Addr{
		netip.MustParseAddr("100.100.100.200"), // Alibaba Cloud
		netip.MustParseAddr("192.0.0.192"),     // Oracle Cloud (legacy)
		netip.MustParseAddr("fd00:ec2::254"),   // AWS IMDS over IPv6
	}
	thisNetwork = netip.MustParsePrefix("0.0.0.0/8")    // reaches localhost on Linux
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96") // embeds an IPv4 address
	broadcastV4 = netip.MustParseAddr("255.255.255.255")

	// blockedHostnames resolve to metadata services; rejected by name so the
	// error is explicit (the dialer would refuse them anyway).
	blockedHostnames = map[string]bool{
		"metadata":                   true,
		"metadata.google.internal":   true,
		"metadata.goog":              true,
		"instance-data":              true,
		"instance-data.ec2.internal": true,
	}
)

// isBlockedIP reports whether ip must never be contacted.
func isBlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return true
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is6() && nat64Prefix.Contains(ip) {
		b := ip.As16()
		return isBlockedIP(netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}))
	}
	switch {
	case ip.IsUnspecified(), ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast(),
		ip.IsInterfaceLocalMulticast(), ip.IsMulticast(), ip == broadcastV4:
		return true
	case ip.Is4() && thisNetwork.Contains(ip):
		return true
	}
	for _, m := range metadataAddrs {
		if ip == m {
			return true
		}
	}
	return false
}

// isBlockedHost reports whether a URL host (name or IP literal) is refused.
func isBlockedHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		return isBlockedIP(ip)
	}
	return blockedHostnames[host]
}

// parseDestination parses an absolute http(s) URL and applies the checks
// common to every channel type. It returns a client-facing message on error
// (never echoing the URL, which embeds credentials).
func parseDestination(raw string, httpsOnly bool) (*url.URL, string) {
	if len(raw) > maxURLLength {
		return nil, "must be at most 2048 characters"
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f {
			return nil, "must not contain spaces or control characters"
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Opaque != "" {
		return nil, "must be an absolute URL"
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && !httpsOnly:
	case httpsOnly:
		return nil, "must be an https:// URL"
	default:
		return nil, "must be an http:// or https:// URL"
	}
	if u.User != nil {
		return nil, "must not contain credentials (user:password@)"
	}
	if u.Hostname() == "" {
		return nil, "must contain a host"
	}
	if isBlockedHost(u.Hostname()) {
		return nil, "must not target a link-local or cloud metadata address"
	}
	return u, ""
}

var (
	discordHosts = map[string]bool{
		"discord.com": true, "discordapp.com": true,
		"ptb.discord.com": true, "canary.discord.com": true,
	}
	discordPathRe = regexp.MustCompile(`^/api(/v[0-9]{1,2})?/webhooks/[0-9]{5,25}/[A-Za-z0-9_-]{20,200}/?$`)
	slackPathRe   = regexp.MustCompile(`^/services/[A-Za-z0-9]{5,40}/[A-Za-z0-9]{5,40}/[A-Za-z0-9]{10,100}/?$`)
)

// officialHost reports whether u targets one of hosts on the default port.
func officialHost(u *url.URL, hosts map[string]bool) bool {
	return hosts[strings.ToLower(u.Hostname())] && (u.Port() == "" || u.Port() == "443")
}

// checkWebhookURL validates a generic webhook URL (http allowed: LAN receivers).
func checkWebhookURL(raw string) string {
	_, msg := parseDestination(raw, false)
	return msg
}

// checkDiscordURL accepts only Discord webhook execution URLs.
func checkDiscordURL(raw string) string {
	u, msg := parseDestination(raw, true)
	if msg != "" {
		return msg
	}
	if !officialHost(u, discordHosts) || !discordPathRe.MatchString(u.EscapedPath()) {
		return "must be a Discord webhook URL (https://discord.com/api/webhooks/...)"
	}
	return ""
}

// checkSlackURL accepts only Slack incoming-webhook URLs.
func checkSlackURL(raw string) string {
	u, msg := parseDestination(raw, true)
	if msg != "" {
		return msg
	}
	if !officialHost(u, map[string]bool{"hooks.slack.com": true}) || !slackPathRe.MatchString(u.EscapedPath()) {
		return "must be a Slack incoming webhook URL (https://hooks.slack.com/services/...)"
	}
	return ""
}

// checkSMTPHost validates an SMTP server host: a hostname or IP literal,
// without spaces or control characters, never a link-local or cloud metadata
// address (a metadata port 25 would be an SSRF just like a webhook).
func checkSMTPHost(host string) string {
	if host == "" {
		return "is required"
	}
	if len(host) > 255 {
		return "must be at most 255 characters"
	}
	for _, r := range host {
		if r <= 0x20 || r == 0x7f {
			return "must not contain spaces or control characters"
		}
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		if isBlockedIP(ip) {
			return "must not target a link-local or cloud metadata address"
		}
		return ""
	}
	if isBlockedHost(host) {
		return "must not target a link-local or cloud metadata address"
	}
	// Not an IP literal: require a dot-separated domain (or localhost) so a
	// bare "smtp" does not silently resolve through search domains.
	if !strings.Contains(host, ".") && host != "localhost" {
		return "must be a hostname (mail.example.com), an IP address or localhost"
	}
	return ""
}
