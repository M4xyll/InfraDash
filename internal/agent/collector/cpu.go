package collector

import (
	"context"
	"errors"
	"sync"

	"github.com/shirou/gopsutil/v4/cpu"
)

// cpuTimes is the subset of /proc/stat aggregate times used for usage.
type cpuTimes struct {
	busy  float64 // everything but idle and iowait
	total float64
}

// cpuSampler computes host CPU usage between two successive reads. It keeps
// its own baseline instead of gopsutil's package-level one, so concurrent
// users (check vs. run in tests) cannot disturb each other.
type cpuSampler struct {
	mu   sync.Mutex
	prev *cpuTimes
}

// percent returns the CPU usage (0..100, all cores) since the previous call,
// and 0 on the first call.
func (s *cpuSampler) percent(ctx context.Context) (float64, error) {
	times, err := cpu.TimesWithContext(ctx, false)
	if err != nil {
		return 0, err
	}
	if len(times) == 0 {
		return 0, errors.New("cpu: no aggregate times")
	}
	cur := toCPUTimes(times[0])
	s.mu.Lock()
	prev := s.prev
	s.prev = &cur
	s.mu.Unlock()
	if prev == nil {
		return 0, nil
	}
	return cpuPercent(*prev, cur), nil
}

func toCPUTimes(t cpu.TimesStat) cpuTimes {
	total := t.User + t.Nice + t.System + t.Idle + t.Iowait + t.Irq + t.Softirq + t.Steal
	return cpuTimes{busy: total - t.Idle - t.Iowait, total: total}
}

// cpuPercent computes busy/total between two samples, clamped to 0..100. A
// counter going backwards (hot-unplugged CPU, suspend) yields 0.
func cpuPercent(prev, cur cpuTimes) float64 {
	dTotal := cur.total - prev.total
	dBusy := cur.busy - prev.busy
	if dTotal <= 0 || dBusy < 0 {
		return 0
	}
	return clampPercent(dBusy/dTotal*100, 100)
}

// cpuStatic is the CPU description, cached because it never changes.
type cpuStatic struct {
	model   string
	cores   int
	threads int
}

// readCPUStatic reads the model and core/thread counts (best effort: each
// part may be missing on exotic platforms).
func readCPUStatic(ctx context.Context) (cpuStatic, error) {
	var out cpuStatic
	var errs []error
	if infos, err := cpu.InfoWithContext(ctx); err == nil && len(infos) > 0 {
		out.model = infos[0].ModelName
		if out.model == "" {
			out.model = joinNonEmpty(infos[0].VendorID, infos[0].Model)
		}
	} else if err != nil {
		errs = append(errs, err)
	}
	if n, err := cpu.CountsWithContext(ctx, false); err == nil {
		out.cores = n
	} else {
		errs = append(errs, err)
	}
	if n, err := cpu.CountsWithContext(ctx, true); err == nil {
		out.threads = n
	} else {
		errs = append(errs, err)
	}
	if out.cores == 0 {
		out.cores = out.threads
	}
	return out, errors.Join(errs...)
}

func joinNonEmpty(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += " "
		}
		out += p
	}
	return out
}
