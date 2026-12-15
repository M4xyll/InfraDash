package collector

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

// Errors returned by fsProbe.
var (
	errStatTimeout = errors.New("statfs timed out (unresponsive mount?)")
	errStatPending = errors.New("a previous statfs on this mount is still blocked")
)

// statFunc returns the usage of the filesystem mounted at path.
type statFunc func(ctx context.Context, path string) (*disk.UsageStat, error)

// fsProbe runs statfs with a timeout. statfs on a dead NFS/CIFS server can
// block in the kernel for minutes and ignores contexts, so each call runs in
// its own goroutine; a mount whose previous call is still blocked is skipped
// instead of piling up goroutines (memory stays bounded by the mount count).
type fsProbe struct {
	timeout time.Duration
	stat    statFunc

	mu      sync.Mutex
	pending map[string]bool
}

func newFSProbe(timeout time.Duration, stat statFunc) *fsProbe {
	return &fsProbe{timeout: timeout, stat: stat, pending: map[string]bool{}}
}

type statResult struct {
	usage *disk.UsageStat
	err   error
}

// usage returns the statfs result for path, or an error after the timeout.
func (p *fsProbe) usage(ctx context.Context, path string) (*disk.UsageStat, error) {
	p.mu.Lock()
	if p.pending[path] {
		p.mu.Unlock()
		return nil, errStatPending
	}
	p.pending[path] = true
	p.mu.Unlock()

	done := make(chan statResult, 1) // buffered: the goroutine never blocks
	go func() {
		u, err := p.stat(context.WithoutCancel(ctx), path)
		p.mu.Lock()
		delete(p.pending, path)
		p.mu.Unlock()
		done <- statResult{usage: u, err: err}
	}()

	timer := time.NewTimer(p.timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.usage, r.err
	case <-timer.C:
		return nil, errStatTimeout
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
