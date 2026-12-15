package monitoring

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"time"
)

// checkSpec is what a checker needs to probe a target.
type checkSpec struct {
	Type           string
	Target         string
	Port           *int
	Timeout        time.Duration
	HTTPMethod     string
	ExpectedStatus string
	HTTPKeyword    string
	VerifyTLS      bool
}

// checkOutcome is the result of one probe.
type checkOutcome struct {
	OK        bool
	LatencyMS *float64
	Error     string
}

// checker probes one kind of target. Implementations must honour ctx and
// spec.Timeout and never panic on network input.
type checker interface {
	Check(ctx context.Context, spec checkSpec) checkOutcome
}

// checkerSet dispatches to the checker of the monitor type.
type checkerSet map[string]checker

func defaultCheckers() checkerSet {
	return checkerSet{
		typeICMP: newICMPChecker(),
		typeTCP:  newTCPChecker(),
		typeHTTP: newHTTPChecker(),
	}
}

// run executes the check of spec, bounded by its timeout.
func (cs checkerSet) run(ctx context.Context, spec checkSpec) checkOutcome {
	c, ok := cs[spec.Type]
	if !ok {
		return failed(fmt.Sprintf("unsupported monitor type %q", spec.Type))
	}
	ctx, cancel := context.WithTimeout(ctx, spec.Timeout)
	defer cancel()
	out := c.Check(ctx, spec)
	out.Error = truncate(out.Error, maxErrorLen)
	return out
}

func failed(msg string) checkOutcome { return checkOutcome{Error: msg} }

// latencyMS converts a duration to milliseconds rounded to 0.01 ms.
func latencyMS(d time.Duration) *float64 {
	v := math.Round(float64(d.Microseconds())/10) / 100
	return &v
}

// describeNetError turns network errors into short, user-facing messages.
func describeNetError(err error, timeout time.Duration) string {
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return fmt.Sprintf("timeout after %d ms", timeout.Milliseconds())
	}
	if errors.Is(err, context.Canceled) {
		return "check cancelled"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		if dnsErr.IsNotFound {
			return "DNS: host " + dnsErr.Name + " not found"
		}
		return "DNS: " + dnsErr.Err
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Err != nil {
		return opErr.Op + ": " + opErr.Err.Error()
	}
	return err.Error()
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
