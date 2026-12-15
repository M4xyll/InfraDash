package integrations

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"time"
)

// Scheduler timing.
const (
	// scheduleRefresh re-reads the schedule even without CRUD notification
	// (e.g. rows edited by another server instance or by hand).
	scheduleRefresh = time.Minute
	// startupSpread bounds the delay of the first runs after start-up so that
	// every integration does not hit its provider in the same second.
	startupSpread = 15 * time.Second
	// changeDelay bounds the delay of the first run of a new or edited
	// integration: users expect its status soon after saving.
	changeDelay = 2 * time.Second
	// panicBackoff slows the loop down after a recovered panic.
	panicBackoff = time.Second
)

// schedItem is a schedulable integration: enabled, of a type that syncs.
type schedItem struct {
	ID       string
	Interval time.Duration
	// Version changes whenever the integration is edited (updated_at).
	Version time.Time
}

// schedEntry is the scheduler's state for one integration.
type schedEntry struct {
	item schedItem
	next time.Time
}

// scheduler triggers periodic syncs. It never runs a sync itself: trigger
// starts one in the background and returns false when one is still in flight
// for the integration, which then simply waits for its next tick.
type scheduler struct {
	load    func(ctx context.Context) ([]schedItem, error)
	trigger func(id string) bool
	log     *slog.Logger
	refresh time.Duration
	now     func() time.Time
	// delay returns a random delay in [0, max).
	delay    func(max time.Duration) time.Duration
	reloadCh chan struct{}
}

func newScheduler(load func(context.Context) ([]schedItem, error), trigger func(string) bool, log *slog.Logger) *scheduler {
	return &scheduler{
		load: load, trigger: trigger, log: log,
		refresh: scheduleRefresh, now: time.Now, delay: randomDelay,
		reloadCh: make(chan struct{}, 1),
	}
}

// reload asks the loop to re-read the schedule (non-blocking: requests are
// coalesced).
func (s *scheduler) reload() {
	select {
	case s.reloadCh <- struct{}{}:
	default:
	}
}

// run is the scheduling loop; it returns when ctx ends. A panic in an
// iteration is logged and the loop goes on.
func (s *scheduler) run(ctx context.Context) {
	st := &schedState{entries: map[string]*schedEntry{}, needLoad: true, first: true}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		wait := s.safeStep(ctx, st)
		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return
		case <-s.reloadCh:
			st.needLoad = true
		case <-timer.C:
		}
	}
}

// schedState is the loop state.
type schedState struct {
	entries  map[string]*schedEntry
	needLoad bool
	first    bool
	nextLoad time.Time
}

func (s *scheduler) safeStep(ctx context.Context, st *schedState) (wait time.Duration) {
	defer func() {
		if p := recover(); p != nil {
			s.log.Error("integrations: scheduler panic", "panic", p, "stack", string(debug.Stack()))
			wait = panicBackoff
		}
	}()
	return s.step(ctx, st)
}

// step reloads the schedule when needed, triggers due syncs and returns how
// long to sleep until the next due run or refresh.
func (s *scheduler) step(ctx context.Context, st *schedState) time.Duration {
	now := s.now()
	if st.needLoad || !now.Before(st.nextLoad) {
		if s.apply(ctx, st, now) {
			st.needLoad, st.first = false, false
		}
		// On failure the current schedule is kept and the load retried at
		// the next refresh.
		st.nextLoad = now.Add(s.refresh)
		st.needLoad = false
	}
	for id, e := range st.entries {
		if now.Before(e.next) {
			continue
		}
		s.trigger(id)
		e.next = now.Add(jittered(e.item.Interval, s.delay))
	}
	wait := st.nextLoad.Sub(now)
	for _, e := range st.entries {
		if d := e.next.Sub(now); d < wait {
			wait = d
		}
	}
	return max(wait, 0)
}

// apply merges the loaded items into the schedule: new and edited
// integrations run soon, removed ones are dropped, the others keep their slot.
func (s *scheduler) apply(ctx context.Context, st *schedState, now time.Time) bool {
	items, err := s.load(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Warn("integrations: load schedule failed", "err", err)
		}
		return false
	}
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		if it.Interval <= 0 {
			continue
		}
		seen[it.ID] = true
		e, ok := st.entries[it.ID]
		switch {
		case !ok && st.first:
			st.entries[it.ID] = &schedEntry{item: it, next: now.Add(s.delay(min(it.Interval, startupSpread)))}
		case !ok:
			st.entries[it.ID] = &schedEntry{item: it, next: now.Add(s.delay(changeDelay))}
		case !e.item.Version.Equal(it.Version) || e.item.Interval != it.Interval:
			e.item = it
			e.next = now.Add(s.delay(changeDelay))
		}
	}
	for id := range st.entries {
		if !seen[id] {
			delete(st.entries, id)
		}
	}
	return true
}

// jittered returns interval ±10 %, so integrations sharing an interval drift
// apart instead of firing together forever.
func jittered(interval time.Duration, delay func(time.Duration) time.Duration) time.Duration {
	spread := interval / 5
	if spread <= 0 {
		return interval
	}
	return interval - interval/10 + delay(spread)
}

func randomDelay(maxDelay time.Duration) time.Duration {
	if maxDelay <= 0 {
		return 0
	}
	return rand.N(maxDelay)
}
