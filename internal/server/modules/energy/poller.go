package energy

import (
	"context"
	"math/rand/v2"
	"runtime/debug"
	"sync"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/events"
)

// Poller timing.
const (
	pollTick = 2 * time.Second
	// pollRefresh re-reads the sources even without a change notification
	// (edits by another instance, asset moves between locations).
	pollRefresh = 30 * time.Second
	// maxConcurrentReads bounds the BMCs and PDUs queried at the same time.
	maxConcurrentReads = 16
	// startupSpread bounds the delay of the first reading of each source so
	// that every BMC is not queried in the same second.
	startupSpread = 15 * time.Second
	writeTimeout  = 10 * time.Second
)

// poller reads every enabled source at its interval and records the
// readings. A source is never read twice at the same time: a slow BMC simply
// misses its turn.
type poller struct {
	m        *Module
	reloadCh chan struct{}
	slots    chan struct{}

	mu       sync.Mutex
	sources  map[string]sourceRow
	pdus     map[string]pduTarget
	next     map[string]time.Time
	inflight map[string]bool
	last     map[string]point
	loadedAt time.Time
}

func newPoller(m *Module) *poller {
	return &poller{
		m: m, reloadCh: make(chan struct{}, 1), slots: make(chan struct{}, maxConcurrentReads),
		sources: map[string]sourceRow{}, pdus: map[string]pduTarget{},
		next: map[string]time.Time{}, inflight: map[string]bool{}, last: map[string]point{},
	}
}

// reload asks the loop to re-read the sources at its next tick (coalesced).
func (p *poller) reload() {
	select {
	case p.reloadCh <- struct{}{}:
	default:
	}
}

// run is the polling loop; it returns when ctx ends.
func (p *poller) run(ctx context.Context) {
	t := time.NewTicker(pollTick)
	defer t.Stop()
	force := true
	for {
		p.safeStep(ctx, force)
		force = false
		select {
		case <-ctx.Done():
			return
		case <-p.reloadCh:
			force = true
		case <-t.C:
		}
	}
}

func (p *poller) safeStep(ctx context.Context, forceLoad bool) {
	defer func() {
		if r := recover(); r != nil {
			p.m.log.Error("energy: poller panicked", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	if !p.m.enabled() {
		return
	}
	now := p.m.now()
	if forceLoad || now.Sub(p.loadedAt) >= pollRefresh {
		if err := p.load(ctx, now); err != nil {
			p.m.log.Warn("energy: load sources", "err", err)
			return
		}
	}
	p.dispatch(ctx, now)
}

// load refreshes the sources and PDUs. A source edited since the last load
// is read again soon; deleted or disabled sources are forgotten.
func (p *poller) load(ctx context.Context, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	rows, err := listSources(ctx, p.m.pool)
	if err != nil {
		return err
	}
	pdus, err := p.m.loadPDUTargets(ctx)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	keep := map[string]bool{}
	fresh := map[string]sourceRow{}
	for _, s := range rows {
		if !s.Enabled {
			continue
		}
		keep[s.AssetID] = true
		old, known := p.sources[s.AssetID]
		switch {
		case !known:
			p.next[s.AssetID] = now.Add(randomDelay(min(startupSpread, s.interval())))
		case !old.UpdatedAt.Equal(s.UpdatedAt):
			p.next[s.AssetID] = now.Add(time.Second)
		}
		fresh[s.AssetID] = s
	}
	for id := range p.sources {
		if !keep[id] {
			delete(p.next, id)
			delete(p.last, id)
		}
	}
	p.sources, p.pdus, p.loadedAt = fresh, pdus, now
	p.m.reader.forget(keep)
	return nil
}

// dispatch starts the readings that are due.
func (p *poller) dispatch(ctx context.Context, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, s := range p.sources {
		if p.inflight[id] || now.Before(p.next[id]) {
			continue
		}
		select {
		case p.slots <- struct{}{}:
		default:
			return // every slot is busy: the rest waits for the next tick
		}
		p.inflight[id] = true
		p.next[id] = now.Add(s.interval())
		go func(s sourceRow, pdus map[string]pduTarget) {
			defer func() { <-p.slots }()
			p.poll(ctx, s, pdus)
		}(s, p.pdus)
	}
}

// poll reads one source and records the outcome.
func (p *poller) poll(ctx context.Context, s sourceRow, pdus map[string]pduTarget) {
	defer func() {
		if r := recover(); r != nil {
			p.m.log.Error("energy: reading panicked", "asset_id", s.AssetID, "panic", r, "stack", string(debug.Stack()))
		}
		p.mu.Lock()
		delete(p.inflight, s.AssetID)
		p.mu.Unlock()
	}()
	watts, err := p.m.readOnce(ctx, s, pdus)
	if ctx.Err() != nil {
		return
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	if err != nil {
		p.m.log.Debug("energy: reading failed", "asset_id", s.AssetID, "type", s.Type, "err", err)
		if serr := storeError(wctx, p.m.pool, s.AssetID, err.Error()); serr != nil {
			p.m.log.Warn("energy: store error status", "asset_id", s.AssetID, "err", serr)
		}
		return
	}
	cur := point{ts: p.m.now().UTC().Truncate(time.Second), watts: watts}
	if err := p.record(wctx, s, cur); err != nil {
		p.m.log.Warn("energy: store reading", "asset_id", s.AssetID, "err", err)
	}
}

// record integrates a reading with the previous one and stores both.
func (p *poller) record(ctx context.Context, s sourceRow, cur point) error {
	p.mu.Lock()
	prev, ok := p.last[s.AssetID]
	p.mu.Unlock()
	if !ok {
		var err error
		if prev, ok, err = lastSample(ctx, p.m.pool, s.AssetID); err != nil {
			return err
		}
	}
	var slices []hourSlice
	if ok {
		slices = integrate(prev, cur, maxGap(s.interval()))
	}
	if err := storeReading(ctx, p.m.pool, s.AssetID, s.LocationID, cur, slices); err != nil {
		return err
	}
	p.mu.Lock()
	if _, still := p.sources[s.AssetID]; still {
		p.last[s.AssetID] = cur
	}
	p.mu.Unlock()
	p.m.bus.Publish(events.EnergyReading, events.EnergyReadingData{
		AssetID: s.AssetID, TS: cur.ts, Watts: round(cur.watts, wattsDecimals),
	})
	return nil
}

// randomDelay returns a random duration in [0, limit).
func randomDelay(limit time.Duration) time.Duration {
	if limit <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(limit)))
}
