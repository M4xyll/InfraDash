package discovery

import (
	"encoding/json"
	"math"
	"strings"
	"unicode/utf8"
)

// Length caps applied to agent-supplied text. Reports are untrusted input: an
// oversized or malformed value must be trimmed, never abort the whole
// reconciliation transaction.
const (
	maxNameLen  = 128 // assets.name rule of the inventory API
	maxShortLen = 255 // hostnames, refs, models, interface names...
	maxImageLen = 512 // container image references
	maxStateLen = 32
)

// clean makes an untrusted string storable: valid UTF-8 without NUL bytes
// (PostgreSQL text rejects both), trimmed, and at most max runes long.
func clean(s string, max int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max]))
}

// i64 converts an unsigned agent value to a bigint column, saturating rather
// than wrapping negative (which would violate the ">= 0" CHECK constraints).
func i64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

// optI64 maps 0 ("unknown" in the protocol) to nil so it never replaces a
// known value.
func optI64(v uint64) *int64 {
	if v == 0 {
		return nil
	}
	x := i64(v)
	return &x
}

// optInt maps non-positive counts to nil and caps them to the integer column.
func optInt(v int) *int {
	if v <= 0 {
		return nil
	}
	if v > math.MaxInt32 {
		v = math.MaxInt32
	}
	return &v
}

// finite returns nil for NaN/Inf (unencodable in JSON events) and clamps
// negative values to 0.
func finite(f float64) *float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	if f < 0 {
		f = 0
	}
	return &f
}

// mergeStr returns the value to store for a discovered text field: the
// reported value when it is known and the field may be overwritten (or is
// still empty), else the current one.
func mergeStr(cur, reported string, overwrite bool) string {
	if reported == "" || (!overwrite && cur != "") {
		return cur
	}
	return reported
}

// mergePtr is mergeStr for nullable numeric fields.
func mergePtr[T comparable](cur, reported *T, overwrite bool) *T {
	if reported == nil || (!overwrite && cur != nil) {
		return cur
	}
	return reported
}

// eqPtr compares two nullable values.
func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// jsonParam encodes rows for a jsonb_to_recordset($n::jsonb) parameter, the
// bulk-write idiom of this package: one statement for any number of rows and
// no hand-maintained parallel arrays.
func jsonParam[T any](rows []T) (string, error) {
	if rows == nil {
		rows = []T{}
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// nonNil returns an empty slice instead of nil (text[] columns are NOT NULL).
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
