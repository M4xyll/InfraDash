package seed

import (
	"context"
	"sync"
	"time"
)

// heartbeat keeps the enrolled agents reporting while the seeding and the
// backfill run (a medium dataset takes minutes): an agent silent for 35 s
// is offline for the server, which would record transitions no month-old
// fleet would have.
type heartbeat struct {
	mu     sync.Mutex
	agents []*FakeAgent
}

func (hb *heartbeat) add(a *FakeAgent) {
	if hb == nil {
		return
	}
	hb.mu.Lock()
	defer hb.mu.Unlock()
	hb.agents = append(hb.agents, a)
}

func (hb *heartbeat) snapshot() []*FakeAgent {
	hb.mu.Lock()
	defer hb.mu.Unlock()
	return append([]*FakeAgent(nil), hb.agents...)
}

// StartHeartbeat reports for every agent EnsureAgent returns from now on,
// every 10 s, until the returned stop function is called. Agents meant to
// be offline are left silent.
func (s *Seeder) StartHeartbeat(ctx context.Context) (stop func()) {
	hb := &heartbeat{}
	s.hb = hb
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			for _, a := range hb.snapshot() {
				if a.H.Host.Agent.OfflineFor > 0 || ctx.Err() != nil {
					continue
				}
				// Failures are retried on the next beat; a revoked token is
				// handled by live mode.
				_ = a.Send(ctx, s.P, time.Now().UTC(), s.Now, nil, false)
			}
		}
	}()
	return func() {
		cancel()
		<-done
		s.hb = nil
	}
}
