package seed

import (
	"fmt"
	"time"
)

// WebhookEvent is one attack in the body of the anti-DDoS webhook
// (docs/api.md, POST /api/hooks/ddos/{id}).
type WebhookEvent struct {
	ID        string     `json:"id"`
	IP        string     `json:"ip"`
	Status    string     `json:"status"`
	Vector    string     `json:"vector"`
	PeakBps   int64      `json:"peak_bps"`
	PeakPps   int64      `json:"peak_pps"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

// HistoryEvents turns the planned attacks into webhook events relative to
// anchor: past attacks are sent already ended, the active one as active.
func (p *Plan) HistoryEvents(anchor time.Time) []WebhookEvent {
	out := make([]WebhookEvent, 0, len(p.Attacks))
	for _, a := range p.Attacks {
		start := anchor.Add(-a.StartAgo).UTC()
		e := WebhookEvent{ID: a.ID, IP: a.IP, Vector: a.Vector, PeakBps: a.PeakBps, PeakPps: a.PeakPps, StartedAt: start, Status: "active"}
		if !a.Active {
			end := start.Add(a.Dur)
			e.Status, e.EndedAt = "ended", &end
		}
		out = append(out, e)
	}
	return out
}

// liveSlot is the period of the short attacks live mode stages, so the
// anti-DDoS page keeps changing while a screenshot session runs.
const liveSlot = 40 * time.Minute

// LiveEvents returns what the scrubbing provider would report at t: the
// planned active attack with peaks that grow slowly (the server only keeps
// the highest peak), and one short attack per slot, active while it lasts
// and ended afterwards. Pure: the same plan and t give the same events.
func (p *Plan) LiveEvents(anchor, t time.Time) []WebhookEvent {
	var out []WebhookEvent
	for _, a := range p.Attacks {
		if !a.Active {
			continue
		}
		start := anchor.Add(-a.StartAgo).UTC()
		grow := 1 + 0.25*clamp(t.Sub(start).Hours()/6, 0, 1) + 0.03*noise(hash64(a.ID), t.Unix()/60)
		out = append(out, WebhookEvent{ID: a.ID, IP: a.IP, Status: "active", Vector: a.Vector,
			PeakBps: int64(float64(a.PeakBps) * grow), PeakPps: int64(float64(a.PeakPps) * grow), StartedAt: start})
	}
	if len(p.Attacks) == 0 || t.Before(anchor) {
		return out
	}
	slot := t.Sub(anchor) / liveSlot
	for _, n := range []time.Duration{slot - 1, slot} {
		if n < 0 {
			continue
		}
		if e, ok := p.liveAttack(anchor, int64(n), t); ok {
			out = append(out, e)
		}
	}
	return out
}

func (p *Plan) liveAttack(anchor time.Time, n int64, t time.Time) (WebhookEvent, bool) {
	r := newRNG(p.Seed, fmt.Sprintf("live-attack-%d", n))
	start := anchor.Add(time.Duration(n)*liveSlot + r.duration(5*time.Minute, 25*time.Minute)).UTC()
	if t.Before(start) {
		return WebhookEvent{}, false
	}
	target := pick(r, p.Attacks)
	e := WebhookEvent{ID: fmt.Sprintf("demo-live-%d", n), IP: target.IP, Vector: pick(r, attackVectors), Status: "active",
		PeakBps: int64(r.logUniform(0.4e9, 9e9)), StartedAt: start}
	e.PeakPps = e.PeakBps / int64(r.between(400, 1100)*8)
	if end := start.Add(r.duration(2*time.Minute, 7*time.Minute)); !t.Before(end) {
		e.Status, e.EndedAt = "ended", &end
	}
	return e, true
}
