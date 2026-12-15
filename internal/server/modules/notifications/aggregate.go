package notifications

import (
	"sort"
	"time"
)

const burstMaxItems = 100 // messages kept per burst (the rest is only counted)

// aggregator folds bursts: when a channel receives more than threshold
// messages within window, the following ones are buffered and sent as one
// summary when the window closes. While the storm lasts the channel gets at
// most one summary per window, then individual messages resume.
//
// Not safe for concurrent use: owned by the dispatcher loop.
type aggregator struct {
	threshold int
	window    time.Duration
	channels  map[string]*burstState
}

type burstState struct {
	recent      []time.Time // arrival times of the last threshold+1 messages
	active      bool
	flushAt     time.Time
	items       []*Message
	overflow    map[string]int
	overflowSev severity
}

func newAggregator(threshold int, window time.Duration) *aggregator {
	return &aggregator{threshold: threshold, window: window, channels: map[string]*burstState{}}
}

// add returns msg when it can be sent right away, or nil when it was buffered.
func (a *aggregator) add(channelID string, msg *Message, now time.Time) *Message {
	st := a.channels[channelID]
	if st == nil {
		st = &burstState{}
		a.channels[channelID] = st
	}
	st.recent = append(st.recent, now)
	if n := len(st.recent) - (a.threshold + 1); n > 0 {
		st.recent = append(st.recent[:0], st.recent[n:]...)
	}
	if st.active {
		st.push(msg)
		return nil
	}
	if len(st.recent) > a.threshold && now.Sub(st.recent[0]) < a.window {
		st.active = true
		st.flushAt = now.Add(a.window)
		st.push(msg)
		return nil
	}
	return msg
}

func (st *burstState) push(msg *Message) {
	if len(st.items) < burstMaxItems {
		st.items = append(st.items, msg)
		return
	}
	if st.overflow == nil {
		st.overflow = map[string]int{}
	}
	st.overflow[msg.Event]++
	if msg.Severity > st.overflowSev {
		st.overflowSev = msg.Severity
	}
}

// flush emits the summaries of bursts whose window closed (a burst of one
// message is sent as is) and forgets idle channels. Ordered by channel.
func (a *aggregator) flush(now time.Time) []channelMessage {
	ids := make([]string, 0, len(a.channels))
	for id := range a.channels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []channelMessage
	for _, id := range ids {
		st := a.channels[id]
		if st.active && !now.Before(st.flushAt) {
			msg := st.items[0]
			if len(st.items) > 1 || len(st.overflow) > 0 {
				msg = summarize(st.items, st.overflow, st.overflowSev, now)
			}
			out = append(out, channelMessage{id, msg})
			st.active, st.items, st.overflow, st.overflowSev = false, nil, nil, sevInfo
		}
		if !st.active && (len(st.recent) == 0 || now.Sub(st.recent[len(st.recent)-1]) >= a.window) {
			delete(a.channels, id)
		}
	}
	return out
}
