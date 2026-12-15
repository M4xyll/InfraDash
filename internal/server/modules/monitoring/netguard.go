package monitoring

import (
	"fmt"
	"net"
	"net/netip"
	"syscall"
)

// Destinations monitors may never reach. Private ranges and loopback stay
// allowed on purpose: InfraDash watches homelabs and internal networks. What
// is refused are addresses that only make sense for SSRF: cloud metadata
// services (which hand out instance credentials), link-local, unspecified,
// broadcast and multicast addresses.
var (
	metadataAddrs = map[netip.Addr]string{
		netip.MustParseAddr("169.254.169.254"): "cloud metadata service",
		netip.MustParseAddr("fd00:ec2::254"):   "cloud metadata service",
		netip.MustParseAddr("100.100.100.200"): "cloud metadata service",
	}
	// nat64Prefix embeds IPv4 addresses in IPv6 (RFC 6052); the embedded
	// address is checked as well so NAT64 cannot be used as a bypass.
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")
	broadcastV4 = netip.MustParseAddr("255.255.255.255")
)

// blockedAddrReason returns why ip may not be monitored ("" when allowed).
func blockedAddrReason(ip netip.Addr) string {
	if !ip.IsValid() {
		return "invalid address"
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is6() && nat64Prefix.Contains(ip) {
		b := ip.As16()
		if r := blockedAddrReason(netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})); r != "" {
			return r
		}
	}
	if r, ok := metadataAddrs[ip]; ok {
		return r
	}
	switch {
	case ip.IsUnspecified():
		return "unspecified address"
	case ip.IsLinkLocalUnicast():
		return "link-local address"
	case ip.IsMulticast(), ip.IsLinkLocalMulticast(), ip.IsInterfaceLocalMulticast():
		return "multicast address"
	case ip == broadcastV4:
		return "broadcast address"
	}
	return ""
}

// checkAddrAllowed returns an error when ip is a forbidden destination.
func checkAddrAllowed(ip netip.Addr) error {
	if r := blockedAddrReason(ip); r != "" {
		return fmt.Errorf("destination %s is not allowed (%s)", ip.Unmap().WithZone(""), r)
	}
	return nil
}

// guardControl is a net.Dialer Control hook. It runs after DNS resolution,
// right before connect(2), for every connection (including each redirect
// hop), so DNS rebinding cannot smuggle a forbidden destination past the
// validation done when the monitor was saved.
func guardControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid destination %q", address)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("invalid destination %q", address)
	}
	return checkAddrAllowed(ip)
}

// newGuardedDialer returns a dialer that refuses forbidden destinations.
func newGuardedDialer() *net.Dialer {
	return &net.Dialer{Control: guardControl, KeepAlive: -1}
}
