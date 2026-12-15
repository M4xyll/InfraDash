package collector

import (
	"context"
	"errors"

	"github.com/shirou/gopsutil/v4/mem"

	"github.com/infradash/infradash/pkg/protocol"
)

// readMemory fills memory and swap usage. Used memory is total - available
// (MemAvailable), which excludes reclaimable page cache like "free" does.
func readMemory(ctx context.Context, m *protocol.HostMetrics) error {
	var errs []error
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		m.MemoryTotal = vm.Total
		if vm.Available <= vm.Total {
			m.MemoryUsed = vm.Total - vm.Available
		}
	} else {
		errs = append(errs, err)
	}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil {
		m.SwapTotal = sw.Total
		m.SwapUsed = min(sw.Used, sw.Total)
	} else {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
