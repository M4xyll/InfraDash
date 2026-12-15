package notifications

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// severity drives colours and emojis in chat formats.
type severity int

const (
	sevInfo severity = iota
	sevOK
	sevWarning
	sevCritical
)

func (s severity) String() string {
	switch s {
	case sevOK:
		return "ok"
	case sevWarning:
		return "warning"
	case sevCritical:
		return "critical"
	}
	return "info"
}

// field is a label/value pair rendered as a table row by chat formats.
type field struct {
	Name  string
	Value string
}

// Message is a channel-agnostic notification; format_*.go render it.
type Message struct {
	Event    string   // NotificationEvent, eventTest or eventSummary
	Subject  string   // damping key ("asset:<id>"); "" = never damped
	Severity severity // colour/emoji family
	Emoji    string
	Title    string  // "web-01 is DOWN"
	Detail   string  // optional explanation, may span lines
	Fields   []field // short facts
	Link     string  // SPA path ("/assets/<id>"), absolute only with a public URL
	Data     any     // JSON "data" of webhook payloads
	At       time.Time
}

// Headline is the one-line human text: "🔴 web-01 is DOWN — agent offline".
// A summary's detail is a list of headlines, so only its title is used.
func (m *Message) Headline() string {
	s := m.HeadTitle()
	if m.Event == eventSummary {
		return s
	}
	if d := firstLine(m.Detail); d != "" {
		s += " — " + d
	}
	return s
}

// HeadTitle is the title with its emoji.
func (m *Message) HeadTitle() string {
	if m.Emoji == "" {
		return m.Title
	}
	return m.Emoji + " " + m.Title
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

// instanceInfo identifies this InfraDash instance in outgoing messages.
type instanceInfo struct {
	Name string
	URL  string // public base URL without trailing slash; "" when unknown
}

// linkFor returns the absolute URL of a SPA path, or "" without a public URL.
func (i instanceInfo) linkFor(path string) string {
	if i.URL == "" || path == "" {
		return ""
	}
	return i.URL + path
}

// testMessage is the sample sent by POST /notifications/channels/{id}/test.
func testMessage(channelName string, inst instanceInfo, at time.Time) *Message {
	text := "If you can read this, the channel “" + channelName + "” works."
	return &Message{
		Event:    eventTest,
		Severity: sevInfo,
		Emoji:    "🔔",
		Title:    "Test notification from " + inst.Name,
		Detail:   text,
		Fields:   []field{{"Channel", channelName}},
		Link:     "/notifications",
		Data:     map[string]any{"message": text, "channel": channelName},
		At:       at,
	}
}

const summaryHeadlines = 10 // headlines listed in a summary text

// summaryItem is one aggregated notification in a summary's webhook data.
type summaryItem struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
	At    string `json:"at"`
}

// summaryData is the webhook data of a summary message.
type summaryData struct {
	Count     int            `json:"count"`
	Counts    map[string]int `json:"counts"`
	Items     []summaryItem  `json:"items"`
	Truncated bool           `json:"truncated"`
}

// summarize folds a burst into one message. overflow counts, per event, the
// messages that were not kept in items (memory bound); overflowSev is their
// highest severity.
func summarize(items []*Message, overflow map[string]int, overflowSev severity, at time.Time) *Message {
	counts := map[string]int{}
	total := len(items)
	for ev, n := range overflow {
		counts[ev] += n
		total += n
	}
	sev := overflowSev
	data := summaryData{Count: total, Counts: counts, Items: make([]summaryItem, 0, len(items)), Truncated: total > len(items)}
	lines := make([]string, 0, summaryHeadlines+1)
	for _, m := range items {
		counts[m.Event]++
		if m.Severity > sev {
			sev = m.Severity
		}
		if len(lines) < summaryHeadlines {
			lines = append(lines, m.Headline())
		}
		data.Items = append(data.Items, summaryItem{Event: m.Event, Data: m.Data, At: m.At.UTC().Format(time.RFC3339)})
	}
	if total > len(lines) {
		lines = append(lines, fmt.Sprintf("…and %d more", total-len(lines)))
	}
	return &Message{
		Event:    eventSummary,
		Severity: sev,
		Emoji:    "📣",
		Title:    fmt.Sprintf("%d notifications in a burst", total),
		Detail:   strings.Join(lines, "\n"),
		Fields:   countFields(counts),
		Link:     "/",
		Data:     data,
		At:       at,
	}
}

// countFields renders per-event counts, most frequent first.
func countFields(counts map[string]int) []field {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	out := make([]field, 0, len(keys))
	for _, k := range keys {
		out = append(out, field{k, strconv.Itoa(counts[k])})
	}
	return out
}
