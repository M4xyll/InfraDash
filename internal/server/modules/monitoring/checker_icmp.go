package monitoring

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"time"

	probing "github.com/prometheus-community/pro-bing"
)

const (
	icmpPackets  = 3
	icmpInterval = 250 * time.Millisecond
)

// Socket modes remembered by icmpChecker (zero value = not probed yet).
const (
	icmpModeUnknown int32 = iota
	icmpModeUnprivileged
	icmpModePrivileged
)

// errICMPNotPermitted explains how to allow pings when the process may
// neither open unprivileged ICMP sockets nor raw sockets.
var errICMPNotPermitted = errors.New("ICMP not permitted: allow unprivileged ping with " +
	"sysctl net.ipv4.ping_group_range (e.g. \"0 2147483647\") or grant the server the NET_RAW capability")

// icmpChecker sends a few echo requests and succeeds when any reply arrives.
type icmpChecker struct {
	// mode remembers which socket kind works on this host so the fallback
	// is only probed once (reset when the permission situation changes).
	mode     atomic.Int32
	resolver *net.Resolver
}

func newICMPChecker() *icmpChecker { return &icmpChecker{resolver: net.DefaultResolver} }

// Check implements checker. Latency is the average round-trip time.
func (c *icmpChecker) Check(ctx context.Context, spec checkSpec) checkOutcome {
	ip, err := c.resolve(ctx, spec.Target)
	if err != nil {
		return failed(describeNetError(err, spec.Timeout))
	}
	if err := checkAddrAllowed(ip); err != nil {
		return failed(err.Error())
	}
	timeout := spec.Timeout
	if dl, ok := ctx.Deadline(); ok {
		timeout = time.Until(dl)
	}
	if timeout <= 0 {
		return failed(describeNetError(context.DeadlineExceeded, spec.Timeout))
	}

	stats, err := c.ping(ctx, ip, timeout)
	if err != nil {
		if errors.Is(err, errICMPNotPermitted) {
			return failed(err.Error())
		}
		return failed(describeNetError(err, spec.Timeout))
	}
	if stats.PacketsRecv == 0 {
		if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return failed("check cancelled")
		}
		return failed(fmt.Sprintf("no echo reply received within %d ms", spec.Timeout.Milliseconds()))
	}
	return checkOutcome{OK: true, LatencyMS: latencyMS(stats.AvgRtt)}
}

// ping tries the remembered socket mode, or unprivileged UDP ping first then
// privileged raw sockets.
func (c *icmpChecker) ping(ctx context.Context, ip netip.Addr, timeout time.Duration) (*probing.Statistics, error) {
	modes := []int32{icmpModeUnprivileged, icmpModePrivileged}
	if m := c.mode.Load(); m != icmpModeUnknown {
		modes = []int32{m}
	}
	for _, mode := range modes {
		stats, err := runPinger(ctx, ip, timeout, mode == icmpModePrivileged)
		if err == nil {
			c.mode.Store(mode)
			return stats, nil
		}
		if !isPermissionError(err) {
			return nil, err
		}
	}
	// Forget the remembered mode so a later capability change is detected.
	c.mode.Store(icmpModeUnknown)
	return nil, errICMPNotPermitted
}

func runPinger(ctx context.Context, ip netip.Addr, timeout time.Duration, privileged bool) (*probing.Statistics, error) {
	p := probing.New("")
	p.SetIPAddr(&net.IPAddr{IP: ip.AsSlice()})
	p.SetPrivileged(privileged)
	p.SetLogger(probing.NoopLogger{})
	p.Count = icmpPackets
	p.Interval = icmpInterval
	p.Timeout = timeout
	p.RecordRtts = false
	p.RecordTTLs = false
	if err := p.RunWithContext(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		return nil, err
	}
	return p.Statistics(), nil
}

func isPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission)
}

// resolve returns the target address, preferring IPv4 for hostnames.
func (c *icmpChecker) resolve(ctx context.Context, target string) (netip.Addr, error) {
	if ip, err := netip.ParseAddr(target); err == nil {
		return ip.Unmap(), nil
	}
	ips, err := c.resolver.LookupNetIP(ctx, "ip", target)
	if err != nil {
		return netip.Addr{}, err
	}
	if len(ips) == 0 {
		return netip.Addr{}, &net.DNSError{Err: "no address found", Name: target, IsNotFound: true}
	}
	for _, ip := range ips {
		if ip.Unmap().Is4() {
			return ip.Unmap(), nil
		}
	}
	return ips[0], nil
}
