package energy

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"syscall"
	"time"
)

// errBlockedDestination is returned for a BMC or PDU address that is not
// allowed.
var errBlockedDestination = errors.New("destination address is not allowed (link-local, multicast or cloud metadata)")

// metadataAddrs are cloud instance-metadata endpoints outside the link-local
// ranges (169.254.169.254 itself is link-local).
var metadataAddrs = []netip.Addr{
	netip.MustParseAddr("100.100.100.200"), // Alibaba Cloud
	netip.MustParseAddr("192.0.0.192"),     // Oracle Cloud (classic)
	netip.MustParseAddr("fd00:ec2::254"),   // AWS IMDS over IPv6
}

var (
	thisNetwork = netip.MustParsePrefix("0.0.0.0/8")
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")
)

// blockedAddr reports the addresses no BMC or PDU lives at: link-local,
// unspecified, multicast/broadcast and cloud metadata, including their
// IPv4-mapped and NAT64 forms. Private and loopback addresses stay allowed:
// management networks are private by nature.
func blockedAddr(a netip.Addr) bool {
	a = a.Unmap()
	if a.Is6() && nat64Prefix.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	if a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || (a.Is4() && thisNetwork.Contains(a)) ||
		a == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return true
	}
	for _, m := range metadataAddrs {
		if a == m {
			return true
		}
	}
	return false
}

// guardControl checks the resolved address right before connecting, so a
// host name resolving to a blocked address (DNS rebinding included) is
// refused for TCP (Redfish) and UDP (IPMI, SNMP) alike.
func guardControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errBlockedDestination
	}
	a, err := netip.ParseAddr(host)
	if err != nil || blockedAddr(a) {
		return errBlockedDestination
	}
	return nil
}

// guardedDial dials with the destination check.
func guardedDial(ctx context.Context, network, address string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: guardControl}
	return d.DialContext(ctx, network, address)
}
