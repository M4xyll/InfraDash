package collector

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/infradash/infradash/pkg/protocol"
)

// machineIDFiles are read in order (systemd, then D-Bus fallback).
var machineIDFiles = []string{"/etc/machine-id", "/var/lib/dbus/machine-id"}

// hostCollector builds HostInfo. The CPU description never changes: it is
// cached after the first complete read.
type hostCollector struct {
	mu  sync.Mutex
	cpu *cpuStatic
}

// cpuInfo returns the cached CPU description, reading it until it succeeds.
func (h *hostCollector) cpuInfo(ctx context.Context) (cpuStatic, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cpu != nil {
		return *h.cpu, nil
	}
	c, err := readCPUStatic(ctx)
	if err == nil {
		h.cpu = &c
	}
	return c, err
}

// info returns the host description. Partial data is returned with an error
// describing what could not be read.
func (h *hostCollector) info(ctx context.Context) (protocol.HostInfo, error) {
	out := protocol.HostInfo{OS: runtime.GOOS, Arch: runtime.GOARCH}
	var errs []error

	if hi, err := host.InfoWithContext(ctx); err == nil {
		out.Hostname = hi.Hostname
		out.Platform = hi.Platform
		out.PlatformVersion = hi.PlatformVersion
		out.KernelVersion = hi.KernelVersion
		out.Virtualization = hi.VirtualizationSystem
		out.VirtualizationRole = hi.VirtualizationRole
		if hi.BootTime > 0 {
			out.BootTime = time.Unix(int64(hi.BootTime), 0).UTC()
		}
	} else {
		errs = append(errs, err)
	}
	if out.Hostname == "" {
		out.Hostname, _ = os.Hostname()
	}
	out.Hostname = strings.TrimSpace(out.Hostname)
	if out.VirtualizationRole != "guest" && out.VirtualizationRole != "host" {
		out.Virtualization, out.VirtualizationRole = "", ""
	}
	out.MachineID = readMachineID()

	c, err := h.cpuInfo(ctx)
	out.CPUModel, out.CPUCores, out.CPUThreads = strings.TrimSpace(c.model), c.cores, c.threads
	if err != nil {
		errs = append(errs, err)
	}

	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		out.MemoryTotal = vm.Total
	} else {
		errs = append(errs, err)
	}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil {
		out.SwapTotal = sw.Total
	} else {
		errs = append(errs, err)
	}
	out.PrimaryIP = PrimaryIP(ctx)
	return out, errors.Join(errs...)
}

// readMachineID returns the 32-hex-digit machine id, "" when unavailable.
func readMachineID() string {
	for _, path := range machineIDFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if id := strings.TrimSpace(string(data)); isMachineID(id) {
			return strings.ToLower(id)
		}
	}
	return ""
}

func isMachineID(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') && !(c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
