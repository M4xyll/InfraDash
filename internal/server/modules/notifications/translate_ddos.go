package notifications

import (
	"encoding/json"
	"strings"
	"time"
)

// ddosPayload is the subset of the integrations module's DDoSEvent API
// struct (docs/api.md §8) needed for messages. The bus carries that struct;
// it is decoded through JSON so this package does not import the module.
type ddosPayload struct {
	ID          string     `json:"id"`
	IP          string     `json:"ip"`
	Status      string     `json:"status"`
	Vector      string     `json:"vector"`
	PeakBps     *float64   `json:"peak_bps"`
	PeakPps     *float64   `json:"peak_pps"`
	StartedAt   *time.Time `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at"`
	Asset       *ddosRef   `json:"asset"`
	Integration *ddosRef   `json:"integration"`
}

type ddosRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ddosMessage builds ddos.started / ddos.ended. The webhook data is the
// published event object, untouched.
func ddosMessage(started bool, data any, at time.Time) (*Message, bool) {
	raw, ok := rawJSON(data)
	if !ok {
		return nil, false
	}
	var p ddosPayload
	if err := json.Unmarshal(raw, &p); err != nil || p.IP == "" {
		return nil, false
	}
	target := p.IP
	if p.Asset != nil && p.Asset.Name != "" {
		target += " (" + p.Asset.Name + ")"
	}
	subject := "ddos:" + p.ID
	if p.ID == "" {
		subject = "ddos:" + p.IP
	}
	m := &Message{Subject: subject, Link: "/ddos", Data: raw, At: at}
	m.Fields = ddosFields(&p)
	peak := ddosPeak(&p)
	if started {
		m.Event, m.Severity, m.Emoji = EventDDoSStarted, sevCritical, "🚨"
		m.Title = "DDoS attack on " + target
		m.Detail = joinNonEmpty(", ", p.Vector, prefixed("peak ", peak))
		return m, true
	}
	m.Event, m.Severity, m.Emoji = EventDDoSEnded, sevOK, "🟢"
	m.Title = "DDoS attack on " + target + " ended"
	if p.StartedAt != nil && p.EndedAt != nil {
		m.Detail = "lasted " + formatDuration(p.EndedAt.Sub(*p.StartedAt))
	}
	m.Detail = joinNonEmpty(", ", m.Detail, prefixed("peak ", peak))
	return m, true
}

func ddosFields(p *ddosPayload) []field {
	out := []field{{"IP", p.IP}}
	if p.Asset != nil && p.Asset.Name != "" {
		out = append(out, field{"Asset", p.Asset.Name})
	}
	if p.Vector != "" {
		out = append(out, field{"Vector", p.Vector})
	}
	if peak := ddosPeak(p); peak != "" {
		out = append(out, field{"Peak", peak})
	}
	if p.Integration != nil && p.Integration.Name != "" {
		out = append(out, field{"Provider", p.Integration.Name})
	}
	return out
}

// ddosPeak renders "1.2 Gbps / 150 kpps" from whichever peaks are known.
func ddosPeak(p *ddosPayload) string {
	var parts []string
	if p.PeakBps != nil && *p.PeakBps > 0 {
		parts = append(parts, formatRate(*p.PeakBps, "bps"))
	}
	if p.PeakPps != nil && *p.PeakPps > 0 {
		parts = append(parts, formatRate(*p.PeakPps, "pps"))
	}
	return strings.Join(parts, " / ")
}

func prefixed(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

func joinNonEmpty(sep string, parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
