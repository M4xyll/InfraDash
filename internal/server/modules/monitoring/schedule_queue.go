package monitoring

import (
	"container/heap"
	"time"
)

// schedEntry is one scheduled monitor.
type schedEntry struct {
	id       string
	interval time.Duration
	next     time.Time
	running  bool
	index    int // position in the heap
}

// schedQueue is a min-heap of monitors ordered by next run time (ties by
// id, for determinism) with an index by monitor id. Not safe for concurrent
// use: only the scheduler goroutine touches it.
type schedQueue struct {
	items entryHeap
	byID  map[string]*schedEntry
}

func newSchedQueue() *schedQueue { return &schedQueue{byID: map[string]*schedEntry{}} }

// Len returns the number of scheduled monitors.
func (q *schedQueue) Len() int { return len(q.items) }

// upsert schedules id every interval, next run at first. An existing entry
// keeps its running flag.
func (q *schedQueue) upsert(id string, interval time.Duration, first time.Time) {
	if e, ok := q.byID[id]; ok {
		e.interval, e.next = interval, first
		heap.Fix(&q.items, e.index)
		return
	}
	e := &schedEntry{id: id, interval: interval, next: first}
	q.byID[id] = e
	heap.Push(&q.items, e)
}

// has reports whether id is scheduled.
func (q *schedQueue) has(id string) bool { _, ok := q.byID[id]; return ok }

// remove unschedules id (no-op when absent).
func (q *schedQueue) remove(id string) {
	e, ok := q.byID[id]
	if !ok {
		return
	}
	heap.Remove(&q.items, e.index)
	delete(q.byID, id)
}

// ids returns every scheduled id.
func (q *schedQueue) ids() []string {
	out := make([]string, 0, len(q.byID))
	for id := range q.byID {
		out = append(out, id)
	}
	return out
}

// peekNext returns the earliest next run time (ok=false when empty).
func (q *schedQueue) peekNext() (time.Time, bool) {
	if len(q.items) == 0 {
		return time.Time{}, false
	}
	return q.items[0].next, true
}

// nextDue returns the next monitor due at now, marks it running and
// reschedules it one interval later. Monitors still running from their
// previous run are skipped for this round (rescheduled, not returned).
func (q *schedQueue) nextDue(now time.Time) (string, bool) {
	for len(q.items) > 0 {
		e := q.items[0]
		if e.next.After(now) {
			return "", false
		}
		e.next = now.Add(e.interval)
		heap.Fix(&q.items, 0)
		if e.running {
			continue
		}
		e.running = true
		return e.id, true
	}
	return "", false
}

// finished clears the running flag of id.
func (q *schedQueue) finished(id string) {
	if e, ok := q.byID[id]; ok {
		e.running = false
	}
}

// entryHeap implements heap.Interface.
type entryHeap []*schedEntry

func (h entryHeap) Len() int { return len(h) }

func (h entryHeap) Less(i, j int) bool {
	if h[i].next.Equal(h[j].next) {
		return h[i].id < h[j].id
	}
	return h[i].next.Before(h[j].next)
}

func (h entryHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}

func (h *entryHeap) Push(x any) {
	e := x.(*schedEntry)
	e.index = len(*h)
	*h = append(*h, e)
}

func (h *entryHeap) Pop() any {
	old := *h
	n := len(old)
	e := old[n-1]
	old[n-1] = nil
	e.index = -1
	*h = old[:n-1]
	return e
}
