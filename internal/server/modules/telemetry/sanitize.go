package telemetry

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Agent-provided strings end up in the UI, logs and the database: they are
// stripped of control characters and bounded.
const (
	maxVersionLen    = 64
	maxHostFieldLen  = 255
	maxCapabilities  = 16
	maxMACAddresses  = 64
	maxInterfaceName = 64
)

// cleanText removes control characters, trims and truncates s to max runes.
func cleanText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == utf8.RuneError {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return strings.TrimSpace(s)
}

var (
	capabilityRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,31}$`)
	macRe        = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)
)

// cleanCapabilities keeps well-formed, de-duplicated capability names
// (unknown future capabilities are stored as-is). nil stays nil: it means
// "not reported" and keeps the stored list.
func cleanCapabilities(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, c := range in {
		c = strings.ToLower(strings.TrimSpace(c))
		if capabilityRe.MatchString(c) && !slices.Contains(out, c) && len(out) < maxCapabilities {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return out
}

// normalizeMACs returns the valid unicast, non-zero MAC addresses of in,
// lower-cased with colon separators and de-duplicated.
func normalizeMACs(in []string) []string {
	var out []string
	for _, m := range in {
		m = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(m), "-", ":"))
		if !macRe.MatchString(m) || m == "00:00:00:00:00:00" || m == "ff:ff:ff:ff:ff:ff" {
			continue
		}
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
		if len(out) >= maxMACAddresses {
			break
		}
	}
	return out
}

// clampU64 converts a counter to int64 for a bigint column.
func clampU64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

// clampFloat bounds f to [lo, hi]; NaN becomes lo.
func clampFloat(f, lo, hi float64) float64 {
	switch {
	case math.IsNaN(f) || f < lo:
		return lo
	case f > hi:
		return hi
	}
	return f
}
