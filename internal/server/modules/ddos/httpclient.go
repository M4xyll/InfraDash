package ddos

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

const (
	// providerTimeout bounds every request to a provider API.
	providerTimeout = 15 * time.Second
	// maxResponseBytes bounds provider responses.
	maxResponseBytes = 2 << 20
	maxRedirects     = 3
)

var (
	errBlockedDestination = errors.New("destination address is not allowed (link-local or cloud metadata)")
	errResponseTooLarge   = fmt.Errorf("response exceeds %d MiB", maxResponseBytes>>20)
)

// newProviderClient returns the HTTP client used to reach provider APIs:
// bounded in time, no redirect to another host or to plain HTTP, and no
// connection to link-local or cloud metadata addresses, checked on the
// resolved address at dial time so DNS tricks cannot bypass it. Private and
// loopback addresses stay allowed: on-premises appliances are legitimate
// targets. useProxy enables the environment proxy, only for fixed,
// well-known endpoints (a proxy would resolve user-supplied hosts itself and
// defeat the dial check).
func newProviderClient(useProxy bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: dialControl}
	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: providerTimeout,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
	}
	if useProxy {
		tr.Proxy = http.ProxyFromEnvironment
	}
	return &http.Client{Timeout: providerTimeout, Transport: tr, CheckRedirect: checkRedirect}
}

// dialControl rejects connections to blocked addresses.
func dialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errBlockedDestination
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || isBlockedAddr(addr) {
		return errBlockedDestination
	}
	return nil
}

// metadataAddrs are cloud instance-metadata endpoints outside link-local
// ranges (169.254.169.254 and fd00:ec2::254-style link-local ones are covered
// by the range checks or listed here).
var metadataAddrs = []netip.Addr{
	netip.MustParseAddr("100.100.100.200"), // Alibaba Cloud
	netip.MustParseAddr("192.0.0.192"),     // Oracle Cloud (classic)
	netip.MustParseAddr("fd00:ec2::254"),   // AWS IMDS over IPv6
	netip.MustParseAddr("255.255.255.255"),
}

var (
	thisNetwork = netip.MustParsePrefix("0.0.0.0/8")
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")
)

// isBlockedAddr reports link-local, unspecified, multicast and metadata
// addresses, including their IPv4-mapped and NAT64 forms.
func isBlockedAddr(a netip.Addr) bool {
	a = a.Unmap()
	if a.Is6() && nat64Prefix.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	if a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || (a.Is4() && thisNetwork.Contains(a)) {
		return true
	}
	for _, m := range metadataAddrs {
		if a == m {
			return true
		}
	}
	return false
}

// checkRedirect follows at most maxRedirects redirects, on the same host and
// without downgrading from HTTPS: credentials sent in custom headers must not
// leak to another server.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	orig := via[0].URL
	if !strings.EqualFold(req.URL.Host, orig.Host) {
		return errors.New("redirect to another host refused")
	}
	if orig.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("redirect from HTTPS to HTTP refused")
	}
	return nil
}

// readLimited reads at most maxResponseBytes from r.
func readLimited(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxResponseBytes {
		return nil, errResponseTooLarge
	}
	return b, nil
}

// describeRequestError turns a transport error into a short message safe to
// show in last_error (no URL: it may carry an API key in its query string).
func describeRequestError(err error) string {
	var netErr net.Error
	switch {
	case errors.Is(err, errBlockedDestination):
		return errBlockedDestination.Error()
	case errors.Is(err, errResponseTooLarge):
		return errResponseTooLarge.Error()
	case errors.As(err, &netErr) && netErr.Timeout():
		return "request timed out"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "DNS resolution failed for " + dnsErr.Name
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return "connection failed: " + opErr.Err.Error()
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return "TLS certificate verification failed"
	}
	if msg := err.Error(); strings.Contains(msg, "redirect") {
		for _, known := range []string{"too many redirects", "redirect to another host refused", "redirect from HTTPS to HTTP refused"} {
			if strings.Contains(msg, known) {
				return known
			}
		}
	}
	return "request failed"
}
