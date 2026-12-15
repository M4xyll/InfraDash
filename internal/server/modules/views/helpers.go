package views

import (
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
)

func ptr[T any](v T) *T { return &v }

// copyPtr returns a pointer to a copy of *p (nil stays nil), so responses never
// alias values owned by the live cache.
func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// utcPtr normalises an optional timestamp to UTC.
func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// round2 rounds to two decimals, the precision of every percentage we expose.
func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

// percent returns part/whole*100 rounded to two decimals (0 when whole <= 0).
func percent(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return round2(part / whole * 100)
}

// bandwidthUsagePct applies the bandwidth rule of docs/api.md §6:
// usage = max(rx, tx) / capacity, links being full duplex.
func bandwidthUsagePct(rxBps, txBps, capacityMbps int64) float64 {
	if capacityMbps <= 0 {
		return 0
	}
	return percent(float64(max(rxBps, txBps)), float64(capacityMbps)*1e6)
}

// joinNonEmpty joins the non-empty parts with sep.
func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// parseUUID validates a UUID and returns its canonical form.
func parseUUID(s string) (string, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}
