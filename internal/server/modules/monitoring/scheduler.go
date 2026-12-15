package monitoring

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultWorkers = 32
	// startJitterMax spreads the first runs after start-up (bounded so that
	// statuses are fresh quickly even for long intervals).
	startJitterMax = 60 * time.Second
	// changeJitterMax delays the first run of a created/updated monitor.
	changeJitterMax  = 2 * time.Second
	updateBuffer     = 256
	minSchedInterval = time.Second
	reloadRetry      = 5 * time.Second
)

// schedItem is a monitor to schedule.
type schedItem struct {
	ID       string
	Interval time.Duration
}

// schedUpdate tells the scheduler that a monitor changed. Active=false
// unschedules it (deleted or disabled).
type schedUpdate struct {
	ID       string
	Interval time.Duration
	Active   bool
}

// scheduler runs monitor checks: a single goroutine owns a min-heap of next
// run times and feeds a fixed pool of workers (no goroutine per monitor).
type scheduler struct {
	clock   clock
	log     *slog.Logger
	workers int
	// load returns every enabled monitor (start-up and resynchronisation).
	load func(ctx context.Context) ([]schedItem, error)
	// check runs one monitor check; it must honour ctx.
	check  func(ctx context.Context, id string)
	jitter func(max time.Duration) time.Duration

	updates chan schedUpdate
	// resync is raised when an update could not be queued: the loop then
	// reloads everything instead of losing the change.
	resync  atomic.Bool
	resyncC chan struct{}
}

func newScheduler(log *slog.Logger, load func(context.Context) ([]schedItem, error), check func(context.Context, string)) *scheduler {
	return &scheduler{
		clock:   realClock{},
		log:     log,
		workers: defaultWorkers,
		load:    load,
		check:   check,
		jitter:  randomJitter,
		updates: make(chan schedUpdate, updateBuffer),
		resyncC: make(chan struct{}, 1),
	}
}

func randomJitter(max time.Duration) time.Duration {
	if max <= 0 {
		return 0
	}
	return rand.N(max)
}

// notify queues a monitor change without ever blocking the caller.
func (s *scheduler) notify(u schedUpdate) {
	select {
	case s.updates <- u:
	default:
		s.resync.Store(true)
		select {
		case s.resyncC <- struct{}{}:
		default:
		}
	}
}

// run is the scheduling loop; it returns when ctx is done, after in-flight
// checks have finished (their context is cancelled too).
func (s *scheduler) run(ctx context.Context) {
	jobs := make(chan string, s.workers)
	done := make(chan string, s.workers)
	var wg sync.WaitGroup
	for range s.workers {
		wg.Add(1)
		go s.worker(ctx, jobs, done, &wg)
	}
	defer func() {
		close(jobs)
		wg.Wait()
	}()

	q := newSchedQueue()
	// Until the first successful load, keep the start-up jitter.
	initial := !s.reload(ctx, q, true)
	busy := 0
	for {
		if s.resync.Swap(false) {
			initial = !s.reload(ctx, q, initial) && initial
		}
		now := s.clock.Now()
		for busy < s.workers {
			id, ok := q.nextDue(now)
			if !ok {
				break
			}
			jobs <- id // never blocks: busy < workers = cap(jobs)
			busy++
		}

		wait := time.Duration(-1)
		if next, ok := q.peekNext(); ok && busy < s.workers {
			wait = next.Sub(now)
		}
		if s.resync.Load() && (wait < 0 || wait > reloadRetry) {
			wait = reloadRetry
		}
		var timerC <-chan time.Time
		stop := func() {}
		if wait >= 0 {
			timerC, stop = s.clock.NewTimer(wait)
		}
		select {
		case <-ctx.Done():
			stop()
			return
		case <-timerC:
		case id := <-done:
			busy--
			q.finished(id)
		case u := <-s.updates:
			s.apply(q, u)
		case <-s.resyncC:
		}
		stop()
	}
}

// apply handles one monitor change.
func (s *scheduler) apply(q *schedQueue, u schedUpdate) {
	if !u.Active {
		q.remove(u.ID)
		return
	}
	q.upsert(u.ID, clampInterval(u.Interval), s.clock.Now().Add(s.jitter(changeJitterMax)))
}

// reload synchronises the queue with the database and reports success. At
// start-up every first run is jittered over the interval (capped) to avoid a
// thundering herd; on resync existing entries keep their schedule.
func (s *scheduler) reload(ctx context.Context, q *schedQueue, initial bool) bool {
	items, err := s.load(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("monitoring: load monitors for scheduling failed", "err", err)
			// Retried after reloadRetry through the resync path.
			s.resync.Store(true)
		}
		return false
	}
	now := s.clock.Now()
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		seen[it.ID] = true
		interval := clampInterval(it.Interval)
		if q.has(it.ID) {
			if e := q.byID[it.ID]; e.interval != interval {
				q.upsert(it.ID, interval, now.Add(s.jitter(changeJitterMax)))
			}
			continue
		}
		max := changeJitterMax
		if initial {
			max = min(interval, startJitterMax)
		}
		q.upsert(it.ID, interval, now.Add(s.jitter(max)))
	}
	for _, id := range q.ids() {
		if !seen[id] {
			q.remove(id)
		}
	}
	return true
}

func clampInterval(d time.Duration) time.Duration {
	return max(d, minSchedInterval)
}

// worker runs checks until jobs is closed; a panicking check is logged and
// does not kill the worker.
func (s *scheduler) worker(ctx context.Context, jobs <-chan string, done chan<- string, wg *sync.WaitGroup) {
	defer wg.Done()
	for id := range jobs {
		s.safeCheck(ctx, id)
		done <- id // never blocks: at most cap(done) checks are in flight
	}
}

func (s *scheduler) safeCheck(ctx context.Context, id string) {
	defer func() {
		if p := recover(); p != nil {
			s.log.Error("monitoring: check panicked", "monitor_id", id, "panic", p)
		}
	}()
	s.check(ctx, id)
}
