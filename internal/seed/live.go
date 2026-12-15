package seed

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// LiveOptions configures live mode.
type LiveOptions struct {
	Interval time.Duration // report period (agents default to 10 s)
	Duration time.Duration // 0 = until interrupted
	Simulate bool          // serve the TCP/HTTP services the monitors check
	// SaveState persists re-enrolled agent credentials.
	SaveState func() error
}

const (
	inventoryEvery = 5 * time.Minute // like the real agent (inventory_interval_seconds)
	ddosEvery      = time.Minute
	summaryEvery   = time.Minute
	reportWorkers  = 8
)

// liveAgent is a fake agent with its inventory schedule.
type liveAgent struct {
	a             *FakeAgent
	nextInventory time.Time
	reenroll      bool
}

// Live keeps the instance moving: every agent of the plan (except the ones
// meant to be offline) reports through the real agent API, the simulated
// services answer the monitors, and the anti-DDoS provider keeps notifying.
// Values continue the backfilled curves (same profiles, same anchor).
func (s *Seeder) Live(ctx context.Context, opts LiveOptions) error {
	if opts.Interval <= 0 {
		opts.Interval = 10 * time.Second
	}
	if opts.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Duration)
		defer cancel()
	}
	anchor := s.St.SeededAt
	if anchor.IsZero() {
		anchor = s.Now
	}
	if err := s.ResolveIDs(ctx); err != nil {
		return err
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	if opts.Simulate {
		wg.Add(1)
		go func() { defer wg.Done(); RunSimulators(ctx, s.P, s.Log) }()
	}
	agents, err := s.liveAgents(ctx, opts.Interval)
	if opts.SaveState != nil {
		if serr := opts.SaveState(); serr != nil && err == nil {
			err = serr
		}
	}
	if err != nil {
		return err
	}
	s.Log("live: %d agents reporting every %s (Ctrl-C to stop)", len(agents), opts.Interval)

	var webhook *WebhookSender
	if s.St.WebhookID != "" && s.St.WebhookSecret != "" {
		webhook = NewWebhookSender(s.C.BaseURL(), s.St.WebhookID, s.St.WebhookSecret)
	}
	ipAsset := map[string]string{}
	for _, a := range s.P.Addresses {
		if a.Asset != "" {
			ipAsset[a.IP] = a.Asset
		}
	}
	ticker := time.NewTicker(opts.Interval)
	defer ticker.Stop()
	var lastDDoS, lastSummary time.Time
	var sent, failed atomic.Int64
	for {
		now := time.Now().UTC()
		events := s.P.LiveEvents(anchor, now)
		boost := Boost{}
		for _, e := range events {
			if key := ipAsset[e.IP]; key != "" && e.Status == "active" {
				// Scrubbing lets a little of the flood through.
				boost[key] = 1 + min(3, float64(e.PeakBps)/8e9)
			}
		}
		if s.tick(ctx, agents, now, anchor, boost, &sent, &failed) && opts.SaveState != nil {
			if err := opts.SaveState(); err != nil {
				s.Log("live: saving the state failed: %v", err)
			}
		}
		if webhook != nil && now.Sub(lastDDoS) >= ddosEvery {
			if _, err := webhook.Send(ctx, events); err != nil && ctx.Err() == nil {
				s.Log("live: anti-DDoS notification failed: %v", err)
			}
			lastDDoS = now
		}
		if now.Sub(lastSummary) >= summaryEvery {
			s.Log("live: %d reports sent, %d failed", sent.Load(), failed.Load())
			lastSummary = now
		}
		select {
		case <-ctx.Done():
			s.Log("live: stopped after %d reports", sent.Load())
			return nil
		case <-ticker.C:
		}
	}
}

// liveAgents makes sure every reporting host has a working agent; the
// first report of each carries its inventory.
func (s *Seeder) liveAgents(ctx context.Context, interval time.Duration) ([]*liveAgent, error) {
	var out []*liveAgent
	hosts := s.P.AgentHosts()
	for i, h := range hosts {
		if h.Host.Agent.OfflineFor > 0 {
			continue
		}
		a, err := s.EnsureAgent(ctx, h, true)
		if err != nil {
			return nil, err
		}
		// Spread the periodic inventories over the period.
		stagger := time.Duration(i) * inventoryEvery / time.Duration(max(len(hosts), 1))
		out = append(out, &liveAgent{a: a, nextInventory: time.Now().Add(inventoryEvery + stagger)})
	}
	return out, nil
}

// tick sends one report per agent with a few workers, then re-enrolls the
// agents whose token was refused (revoked or deleted from the UI). It
// reports whether credentials changed.
func (s *Seeder) tick(ctx context.Context, agents []*liveAgent, now, anchor time.Time, boost Boost, sent, failed *atomic.Int64) bool {
	jobs := make(chan *liveAgent)
	var wg sync.WaitGroup
	for range reportWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for la := range jobs {
				inv := now.After(la.nextInventory)
				err := la.a.Send(ctx, s.P, now, anchor, boost, inv)
				switch {
				case err == nil:
					sent.Add(1)
					if inv {
						la.nextInventory = now.Add(inventoryEvery)
					}
				case IsUnauthorized(err):
					la.reenroll = true
					failed.Add(1)
				case IsRateLimited(err), ctx.Err() != nil:
					failed.Add(1)
				default:
					failed.Add(1)
					s.Log("live: report of %s failed: %v", la.a.H.Host.Name, err)
				}
			}
		}()
	}
	for _, la := range agents {
		select {
		case jobs <- la:
		case <-ctx.Done():
		}
	}
	close(jobs)
	wg.Wait()
	changed := false
	for _, la := range agents {
		if !la.reenroll || ctx.Err() != nil {
			continue
		}
		s.Log("live: agent of %s was refused, enrolling it again", la.a.H.Host.Name)
		delete(s.St.Agents, la.a.H.Host.Key)
		if a, err := s.EnsureAgent(ctx, la.a.H, true); err == nil {
			la.a, la.reenroll, changed = a, false, true
		} else {
			s.Log("live: re-enrollment of %s failed: %v", la.a.H.Host.Name, err)
		}
	}
	return changed
}
