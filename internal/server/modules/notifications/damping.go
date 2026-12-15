package notifications

import (
	"sort"
	"time"
)

// damper implements flap damping: at most one notification per window for
// the same (channel, subject, event). A suppressed notification is not simply
// lost: it is kept as pending and released when the window expires if it
// still describes the latest state of the subject and that state differs from
// what the channel last received. So "down, up, down" within a minute yields
// "down, up" immediately and "down" a minute later, never a stale "up".
//
// Not safe for concurrent use: owned by the dispatcher loop.
type damper struct {
	window   time.Duration
	seq      uint64
	subjects map[subjectKey]*subjectState
}

type subjectKey struct{ channel, subject string }

type subjectState struct {
	sentAt     map[string]time.Time // event → last delivery time
	lastEvent  string               // event most recently delivered for the subject
	lastSentAt time.Time
	latestSeq  uint64 // sequence of the newest event observed for the subject
	pending    map[string]pendingMessage
}

type pendingMessage struct {
	msg *Message
	due time.Time
	seq uint64
}

// channelMessage is a message addressed to one channel.
type channelMessage struct {
	channelID string
	msg       *Message
}

func newDamper(window time.Duration) *damper {
	return &damper{window: window, subjects: map[subjectKey]*subjectState{}}
}

// admit reports whether msg may be sent to the channel now; when not, it is
// kept as pending (replacing an older pending one for the same event).
func (d *damper) admit(channelID string, msg *Message, now time.Time) bool {
	if msg.Subject == "" {
		return true
	}
	d.seq++
	k := subjectKey{channelID, msg.Subject}
	st := d.subjects[k]
	if st == nil {
		st = &subjectState{sentAt: map[string]time.Time{}, pending: map[string]pendingMessage{}}
		d.subjects[k] = st
	}
	st.latestSeq = d.seq
	if last, ok := st.sentAt[msg.Event]; ok && now.Sub(last) < d.window {
		st.pending[msg.Event] = pendingMessage{msg: msg, due: last.Add(d.window), seq: d.seq}
		return false
	}
	delete(st.pending, msg.Event) // superseded by this newer message
	st.record(msg.Event, now)
	return true
}

func (st *subjectState) record(event string, now time.Time) {
	st.sentAt[event] = now
	st.lastEvent = event
	st.lastSentAt = now
}

// flush releases the pending messages that are due and still relevant, and
// forgets subjects that went quiet. Output is ordered by channel then subject.
func (d *damper) flush(now time.Time) []channelMessage {
	var out []channelMessage
	keys := make([]subjectKey, 0, len(d.subjects))
	for k := range d.subjects {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].channel != keys[j].channel {
			return keys[i].channel < keys[j].channel
		}
		return keys[i].subject < keys[j].subject
	})
	for _, k := range keys {
		st := d.subjects[k]
		for ev, p := range st.pending {
			if now.Before(p.due) {
				continue
			}
			delete(st.pending, ev)
			// Superseded by a newer event, or the channel already shows this state.
			if p.seq != st.latestSeq || st.lastEvent == ev {
				continue
			}
			st.record(ev, now)
			out = append(out, channelMessage{k.channel, p.msg})
		}
		if len(st.pending) == 0 && now.Sub(st.lastSentAt) >= d.window {
			delete(d.subjects, k)
		}
	}
	return out
}

// size returns the number of tracked subjects (tests, memory checks).
func (d *damper) size() int { return len(d.subjects) }
