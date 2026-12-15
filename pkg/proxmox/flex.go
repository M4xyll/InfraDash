package proxmox

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Proxmox serializes values inconsistently across endpoints and versions:
// numbers may arrive as strings ("4096"), booleans as 0/1 or "1", and optional
// fields may be null or missing. The flex* types below decode all of these
// forms and fall back to the zero value instead of failing the whole response
// because of one odd field: a monitoring tool must degrade, not break.

// flexString accepts a JSON string, number or boolean.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	switch {
	case len(b) == 0 || bytes.Equal(b, []byte("null")):
		*f = ""
	case b[0] == '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			*f = ""
			return nil
		}
		*f = flexString(s)
	case b[0] == '{' || b[0] == '[':
		*f = ""
	default:
		*f = flexString(b)
	}
	return nil
}

// flexFloat accepts a JSON number, a numeric string or a boolean.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	*f = flexFloat(parseFlexNumber(b))
	return nil
}

// flexInt accepts the same inputs as flexFloat and truncates toward zero.
type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	v := parseFlexNumber(b)
	switch {
	case v >= math.MaxInt64:
		*f = math.MaxInt64
	case v <= math.MinInt64:
		*f = math.MinInt64
	default:
		*f = flexInt(v)
	}
	return nil
}

// flexUint accepts the same inputs as flexFloat; negative values become 0.
type flexUint uint64

func (f *flexUint) UnmarshalJSON(b []byte) error {
	v := parseFlexNumber(b)
	switch {
	case v <= 0:
		*f = 0
	case v >= math.MaxUint64:
		*f = math.MaxUint64
	default:
		*f = flexUint(v)
	}
	return nil
}

// flexBool accepts true/false, numbers (non-zero = true) and the strings
// "1"/"0", "true"/"false", "yes"/"no", "on"/"off".
type flexBool bool

func (f *flexBool) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	switch {
	case bytes.Equal(b, []byte("true")):
		*f = true
	case bytes.Equal(b, []byte("false")), bytes.Equal(b, []byte("null")), len(b) == 0:
		*f = false
	case b[0] == '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			*f = false
			return nil
		}
		*f = flexBool(parseBoolString(s))
	default:
		*f = parseFlexNumber(b) != 0
	}
	return nil
}

// parseBoolString interprets the textual booleans used in Proxmox configs.
func parseBoolString(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	case "", "0", "false", "no", "off":
		return false
	}
	return parseNumberString(s) != 0
}

// parseFlexNumber decodes a JSON number, numeric string or boolean; anything
// else (null, objects, garbage) yields 0. NaN and infinities are rejected.
func parseFlexNumber(b []byte) float64 {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return 0
	}
	switch b[0] {
	case 't':
		if bytes.Equal(b, []byte("true")) {
			return 1
		}
		return 0
	case '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return 0
		}
		return parseNumberString(s)
	case '{', '[', 'n', 'f':
		return 0
	}
	return parseNumberString(string(b))
}

func parseNumberString(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}
