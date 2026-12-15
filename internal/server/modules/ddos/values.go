package ddos

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

var errNotATimestamp = errors.New("not a timestamp")

// Layouts accepted for textual timestamps besides numeric epochs. Layouts
// without an offset are read as UTC.
var timestampLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
}

// parseTimestamp reads provider timestamps: RFC 3339 strings or unix epochs
// (number or numeric string) in seconds, milliseconds, microseconds or
// nanoseconds, told apart by magnitude. 0 means "not set" (found=false).
func parseTimestamp(v any) (t time.Time, found bool, err error) {
	switch x := v.(type) {
	case nil:
		return time.Time{}, false, nil
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return time.Time{}, false, nil
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return epochToTime(f)
		}
		for _, layout := range timestampLayouts {
			if t, err := time.Parse(layout, s); err == nil {
				return t.UTC(), true, nil
			}
		}
		return time.Time{}, false, errNotATimestamp
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return time.Time{}, false, errNotATimestamp
		}
		return epochToTime(f)
	case float64:
		return epochToTime(x)
	case int64:
		return epochToTime(float64(x))
	case int:
		return epochToTime(float64(x))
	}
	return time.Time{}, false, errNotATimestamp
}

// epochToTime converts a unix epoch, guessing its unit: seconds stay below
// 1e11 until year 5138, so larger values are finer units.
func epochToTime(f float64) (time.Time, bool, error) {
	switch {
	case math.IsNaN(f) || math.IsInf(f, 0) || f < 0:
		return time.Time{}, false, errNotATimestamp
	case f == 0:
		return time.Time{}, false, nil
	case f >= 1e17: // nanoseconds
		return time.Unix(0, int64(f)).UTC(), true, nil
	case f >= 1e14: // microseconds
		return time.UnixMicro(int64(f)).UTC(), true, nil
	case f >= 1e11: // milliseconds
		return time.UnixMilli(int64(f)).UTC(), true, nil
	default:
		sec, frac := math.Modf(f)
		return time.Unix(int64(sec), int64(frac*1e9)).UTC(), true, nil
	}
}

// scalarString renders a JSON scalar as text ("" for null, objects, arrays).
func scalarString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// scalarRate reads a non-negative rate from a JSON number or numeric string
// (ok=false when present but not a valid rate).
func scalarRate(v any) (*int64, bool) {
	var f float64
	switch x := v.(type) {
	case nil:
		return nil, true
	case json.Number:
		if n, err := x.Int64(); err == nil {
			if n < 0 {
				return nil, false
			}
			return &n, true
		}
		var err error
		if f, err = x.Float64(); err != nil {
			return nil, false
		}
	case float64:
		f = x
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return nil, true
		}
		var err error
		if f, err = strconv.ParseFloat(s, 64); err != nil {
			return nil, false
		}
	default:
		return nil, false
	}
	return rateValue(&f)
}

// truthy interprets a JSON value as a boolean flag.
func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case json.Number:
		f, err := x.Float64()
		return err == nil && f != 0
	case float64:
		return x != 0
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "", "0", "false", "no", "off", "none", "null":
			return false
		}
		return true
	}
	return false
}
