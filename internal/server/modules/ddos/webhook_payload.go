package ddos

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

// maxWebhookEvents bounds the number of events per webhook request.
const maxWebhookEvents = 500

// webhookPayload is the body of POST /api/hooks/ddos/{integration_id}.
type webhookPayload struct {
	Events []webhookEvent `json:"events"`
}

type webhookEvent struct {
	ID        string     `json:"id"`
	IP        string     `json:"ip"`
	Status    string     `json:"status"`
	Vector    *string    `json:"vector"`
	PeakBps   *float64   `json:"peak_bps"` // float: senders may write 1.5e9
	PeakPps   *float64   `json:"peak_pps"`
	StartedAt *time.Time `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
}

// decodeWebhookPayload strictly decodes body (unknown fields rejected).
func decodeWebhookPayload(body []byte) (webhookPayload, error) {
	var p webhookPayload
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		var typeErr *json.UnmarshalTypeError
		var timeErr *time.ParseError
		switch {
		case errors.As(err, &typeErr) && typeErr.Field != "":
			return p, httpx.FieldError(typeErr.Field, "has an invalid type")
		case errors.As(err, &timeErr):
			return p, httpx.BadRequest("Timestamps must be RFC 3339")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			return p, httpx.FieldError(field, "is not a known field")
		default:
			return p, httpx.BadRequest("Malformed JSON body")
		}
	}
	if _, err := dec.Token(); err != io.EOF {
		return p, httpx.BadRequest("Request body must contain a single JSON object")
	}
	return p, nil
}

// toObservations validates the payload against the contract and converts it.
// All errors are reported at once, keyed "events[i].field".
func (p webhookPayload) toObservations() ([]Observation, error) {
	v := httpx.NewValidator()
	if p.Events == nil {
		v.Add("events", "is required")
	}
	if len(p.Events) > maxWebhookEvents {
		v.Add("events", fmt.Sprintf("must contain at most %d events", maxWebhookEvents))
		return nil, v.Err()
	}
	out := make([]Observation, 0, len(p.Events))
	for i, e := range p.Events {
		key := func(f string) string { return fmt.Sprintf("events[%d].%s", i, f) }
		id := strings.TrimSpace(e.ID)
		v.Required(key("id"), id)
		v.MaxLen(key("id"), id, maxExternalIDLen)
		v.NoControlChars(key("id"), id, false)
		if _, err := parseHostIP(e.IP); err != nil {
			v.Add(key("ip"), "must be a valid IP address")
		}
		v.OneOf(key("status"), e.Status, StatusActive, StatusEnded)
		o := Observation{ExternalID: id, IP: e.IP, Active: e.Status == StatusActive}
		if e.Vector != nil {
			v.MaxLen(key("vector"), *e.Vector, maxVectorLen)
			o.Vector = *e.Vector
		}
		var ok bool
		if o.PeakBps, ok = rateValue(e.PeakBps); !ok {
			v.Add(key("peak_bps"), "must be a non-negative number")
		}
		if o.PeakPps, ok = rateValue(e.PeakPps); !ok {
			v.Add(key("peak_pps"), "must be a non-negative number")
		}
		if e.StartedAt != nil {
			o.StartedAt = e.StartedAt.UTC()
		}
		if e.EndedAt != nil {
			o.EndedAt = e.EndedAt.UTC()
			if e.StartedAt != nil && o.EndedAt.Before(o.StartedAt) {
				v.Add(key("ended_at"), "must not be before started_at")
			}
		}
		out = append(out, o)
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// rateValue converts an optional JSON number to a rate (ok=false when
// negative, not finite or out of range).
func rateValue(f *float64) (*int64, bool) {
	if f == nil {
		return nil, true
	}
	if math.IsNaN(*f) || math.IsInf(*f, 0) || *f < 0 || *f >= math.MaxInt64 {
		return nil, false
	}
	n := int64(math.Round(*f))
	return &n, true
}
