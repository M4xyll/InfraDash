package seed

import (
	"fmt"
	"iter"
	"math"
	"time"
)

const (
	// MonitorHistory is how far back check results are drawn.
	MonitorHistory = 7 * 24 * time.Hour
	// flapHistory: a flapping service started flapping this long ago (it
	// would ruin a week of uptime otherwise).
	flapHistory = 2 * time.Hour
)

// MonitorResult is one stored check result.
type MonitorResult struct {
	TS      time.Time
	OK      bool
	Latency float64 // ms, meaningful when OK
	Error   string
}

// StatusEvent is a status transition of an asset or a monitor (plan keys).
type StatusEvent struct {
	Asset, Monitor   string
	From, To, Reason string
	At               time.Time
}

// downAt reports whether the monitored service is failing at t.
func (m *Monitor) downAt(t, anchor time.Time) bool {
	if m.DownFor > 0 && !t.Before(anchor.Add(-m.DownFor)) {
		return true
	}
	for _, w := range m.Outages {
		start := anchor.Add(-w.Ago)
		if !t.Before(start) && t.Before(start.Add(w.Dur)) {
			return true
		}
	}
	if m.Flap != nil && !t.Before(anchor.Add(-flapHistory)) {
		return m.Flap.DownAt(t)
	}
	return false
}

// DownAt reports whether a flapping service is in its failing phase at t.
func (f *Flap) DownAt(t time.Time) bool {
	if f == nil || f.Every <= 0 {
		return false
	}
	phase := time.Duration(t.UnixNano()-int64(f.Offset)) % f.Every
	if phase < 0 {
		phase += f.Every
	}
	return phase < f.Down
}

// failError is the error the server's checker records for a failure
// (same wording as internal/server/modules/monitoring).
func (m *Monitor) failError(t time.Time) string {
	if m.FailError != "" {
		return m.FailError
	}
	timeout := fmt.Sprintf("timeout after %d ms", m.Timeout)
	switch m.Type {
	case "icmp":
		return fmt.Sprintf("no echo reply received within %d ms", m.Timeout)
	case "tcp":
		if t.Unix()/3600%2 == 0 {
			return timeout
		}
		return "dial: connect: connection refused"
	default:
		if t.Unix()/3600%3 == 0 {
			return timeout
		}
		return fmt.Sprintf("unexpected status 502 (expected %s)", m.Expected)
	}
}

// latencyAt is the response time of a successful check: a little slower
// at the evening peak, with jitter and rare slow answers.
func (m *Monitor) latencyAt(t time.Time) float64 {
	key := hash64(m.Name)
	v := m.BaseLatency * (1 + 0.3*shape(t, 20)) * (1 + 0.12*noise(key, t.Unix()))
	if noise(key^0xbeef, t.Unix()) > 0.96 {
		v *= 3.5
	}
	return math.Max(0.05, math.Round(v*100)/100)
}

// Results yields the check results in [anchor-MonitorHistory, anchor), at
// the monitor's interval with a stable per-monitor phase.
func (m *Monitor) Results(anchor time.Time) iter.Seq[MonitorResult] {
	step := time.Duration(max(m.Interval, 5)) * time.Second
	phase := time.Duration(hash64(m.Name) % uint64(step))
	start := anchor.Add(-MonitorHistory).Truncate(step).Add(phase)
	return func(yield func(MonitorResult) bool) {
		for t := start; t.Before(anchor); t = t.Add(step) {
			r := MonitorResult{TS: t.UTC(), OK: !m.downAt(t, anchor)}
			if r.OK {
				r.Latency = m.latencyAt(t)
			} else {
				r.Error = m.failError(t)
			}
			if !yield(r) {
				return
			}
		}
	}
}

// MonitorFinal is the state of the monitor row when the history ends.
type MonitorFinal struct {
	Status    string
	Failures  int
	Last      MonitorResult
	ChangedAt time.Time
}

// Replay runs the server's monitor state machine over the results (down
// after Threshold consecutive failures, up on a success) and returns the
// transitions and the final state. The monitor is up when history starts.
func (m *Monitor) Replay(anchor time.Time) ([]StatusEvent, MonitorFinal) {
	var out []StatusEvent
	st := MonitorFinal{Status: "up", ChangedAt: anchor.Add(-MonitorHistory)}
	for r := range m.Results(anchor) {
		st.Last = r
		if r.OK {
			if st.Status == "down" {
				out = append(out, StatusEvent{Monitor: m.Key, From: "down", To: "up", Reason: "check succeeded", At: r.TS})
				st.ChangedAt = r.TS
			}
			st.Status, st.Failures = "up", 0
			continue
		}
		st.Failures++
		if st.Failures >= m.Threshold && st.Status != "down" {
			reason := "check failed: " + r.Error
			if st.Failures > 1 {
				reason = fmt.Sprintf("%d consecutive failures: %s", st.Failures, r.Error)
			}
			out = append(out, StatusEvent{Monitor: m.Key, From: st.Status, To: "down", Reason: reason, At: r.TS})
			st.Status, st.ChangedAt = "down", r.TS
		}
	}
	return out, st
}

// MonitorEvents returns the transitions of Replay.
func (m *Monitor) MonitorEvents(anchor time.Time) []StatusEvent {
	ev, _ := m.Replay(anchor)
	return ev
}
