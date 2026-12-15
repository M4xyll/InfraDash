package collector

import (
	"context"
	"net"
	"net/netip"
	"time"
)

// Documentation addresses (RFC 5737 / RFC 3849): routed through the default
// route like any Internet destination, never actually contacted.
const (
	probeIPv4 = "192.0.2.1:9"
	probeIPv6 = "[2001:db8::1]:9"
)

// PrimaryIP returns the source address the kernel selects for the default
// route, IPv4 first. "Connecting" a UDP socket only performs the route lookup:
// no packet is sent and no privilege is needed. Returns "" when the host has
// no default route.
func PrimaryIP(ctx context.Context) string {
	for _, target := range []struct{ network, addr string }{{"udp4", probeIPv4}, {"udp6", probeIPv6}} {
		if ip := routeSource(ctx, target.network, target.addr); ip != "" {
			return ip
		}
	}
	return ""
}

func routeSource(ctx context.Context, network, addr string) string {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return ""
	}
	defer conn.Close()
	ua, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return ""
	}
	ip, ok := netip.AddrFromSlice(ua.IP)
	if !ok {
		return ""
	}
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsLoopback() {
		return ""
	}
	return ip.WithZone("").String()
}
