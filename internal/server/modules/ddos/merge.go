package ddos

import (
	"bytes"
	"encoding/json"
	"time"
)

// eventState is the mutable part of a ddos_events row.
type eventState struct {
	Status    string
	Vector    string
	PeakBps   *int64
	PeakPps   *int64
	StartedAt time.Time
	EndedAt   *time.Time
	Details   map[string]any
}

// change is the visible effect of an observation, mapped to a bus event.
type change int

const (
	changeNone    change = iota // nothing worth publishing
	changeStarted               // events.DDoSEventStarted
	changeUpdated               // events.DDoSEventUpdated
	changeEnded                 // events.DDoSEventEnded
)

// newEventState builds the row of a first-seen attack.
func newEventState(o Observation, now time.Time) (eventState, change) {
	s := eventState{
		Status:    StatusActive,
		Vector:    o.Vector,
		PeakBps:   o.PeakBps,
		PeakPps:   o.PeakPps,
		StartedAt: o.StartedAt,
		Details:   o.Details,
	}
	if s.StartedAt.IsZero() {
		s.StartedAt = now
	}
	if o.Active {
		return s, changeStarted
	}
	s.Status = StatusEnded
	end := endTime(o, s.StartedAt, now)
	s.EndedAt = &end
	// Reported after the fact (e.g. a webhook sent once mitigation stopped):
	// only the end is published.
	return s, changeEnded
}

// mergeEvent applies an observation to a known attack. Peaks only grow, an
// empty vector or details never erase known ones, started_at can only move
// earlier. The provider is the source of truth for the status: an ended
// attack reported active again is reopened (polling providers may have
// dropped it from one response). dirty reports whether the row changed.
func mergeEvent(cur eventState, o Observation, now time.Time) (next eventState, ch change, dirty bool) {
	next = cur
	next.PeakBps = maxPtr(cur.PeakBps, o.PeakBps)
	next.PeakPps = maxPtr(cur.PeakPps, o.PeakPps)
	if o.Vector != "" {
		next.Vector = o.Vector
	}
	if len(o.Details) > 0 {
		next.Details = o.Details
	}
	if !o.StartedAt.IsZero() && o.StartedAt.Before(cur.StartedAt) {
		next.StartedAt = o.StartedAt
	}
	visible := !eqPtr(next.PeakBps, cur.PeakBps) || !eqPtr(next.PeakPps, cur.PeakPps) || next.Vector != cur.Vector

	switch {
	case cur.Status == StatusActive && !o.Active:
		next.Status = StatusEnded
		end := endTime(o, next.StartedAt, now)
		next.EndedAt = &end
		ch = changeEnded
	case cur.Status == StatusEnded && o.Active:
		next.Status = StatusActive
		next.EndedAt = nil
		ch = changeUpdated
	case cur.Status == StatusEnded && !o.Active && !o.EndedAt.IsZero():
		end := endTime(o, next.StartedAt, now)
		next.EndedAt = &end
	}
	if next.EndedAt != nil && next.EndedAt.Before(next.StartedAt) {
		end := next.StartedAt
		next.EndedAt = &end
	}
	if ch == changeNone && visible {
		ch = changeUpdated
	}
	dirty = ch != changeNone || !next.StartedAt.Equal(cur.StartedAt) ||
		!eqTimePtr(next.EndedAt, cur.EndedAt) || !sameJSON(next.Details, cur.Details)
	return next, ch, dirty
}

// endTime is the reported end, or now, never before the start.
func endTime(o Observation, startedAt, now time.Time) time.Time {
	end := o.EndedAt
	if end.IsZero() {
		end = now
	}
	if end.Before(startedAt) {
		end = startedAt
	}
	return end
}

func maxPtr(a, b *int64) *int64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case *b > *a:
		return b
	default:
		return a
	}
}

func eqPtr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func eqTimePtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// sameJSON compares two detail maps by their encoding: values decoded from
// the database (float64) and from providers (json.Number) differ in Go type
// but not in meaning.
func sameJSON(a, b map[string]any) bool {
	ra, errA := json.Marshal(a)
	rb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ra, rb)
}
