package monitoring

import (
	"context"
	"net"
	"strconv"
	"time"
)

// tcpChecker succeeds when a TCP connection to target:port is established.
type tcpChecker struct {
	dialer *net.Dialer
}

func newTCPChecker() *tcpChecker { return &tcpChecker{dialer: newGuardedDialer()} }

// Check implements checker. Latency is the connection setup time (DNS
// resolution included).
func (c *tcpChecker) Check(ctx context.Context, spec checkSpec) checkOutcome {
	if spec.Port == nil {
		return failed("no port configured")
	}
	addr := net.JoinHostPort(spec.Target, strconv.Itoa(*spec.Port))
	start := time.Now()
	conn, err := c.dialer.DialContext(ctx, "tcp", addr)
	elapsed := time.Since(start)
	if err != nil {
		return failed(describeNetError(err, spec.Timeout))
	}
	_ = conn.Close()
	return checkOutcome{OK: true, LatencyMS: latencyMS(elapsed)}
}
