package collector

import (
	"context"
	"errors"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"

	"github.com/infradash/infradash/pkg/protocol"
)

// readLoad fills load averages, uptime and the process count.
func readLoad(ctx context.Context, m *protocol.HostMetrics) error {
	var errs []error
	if avg, err := load.AvgWithContext(ctx); err == nil {
		m.Load1, m.Load5, m.Load15 = avg.Load1, avg.Load5, avg.Load15
	} else {
		errs = append(errs, err)
	}
	if up, err := host.UptimeWithContext(ctx); err == nil {
		m.UptimeSeconds = up
	} else {
		errs = append(errs, err)
	}
	if misc, err := load.MiscWithContext(ctx); err == nil {
		m.Processes = misc.ProcsTotal
	} else {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
