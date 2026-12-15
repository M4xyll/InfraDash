package monitoring

import (
	"errors"
	"strconv"
	"strings"
)

// statusRange is an inclusive range of HTTP status codes.
type statusRange struct{ lo, hi int }

// statusSet is a parsed expected_status expression ("200", "200-299",
// "200,204,301-302").
type statusSet []statusRange

const (
	maxExpectedStatusLen   = 128
	maxExpectedStatusItems = 32
	minHTTPStatus          = 100
	maxHTTPStatus          = 599
)

// parseExpectedStatus parses an expected_status expression. Spaces around
// items are tolerated; codes must lie in 100..599 and ranges must be ordered.
func parseExpectedStatus(s string) (statusSet, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("is required")
	}
	if len(s) > maxExpectedStatusLen {
		return nil, errors.New("is too long")
	}
	parts := strings.Split(s, ",")
	if len(parts) > maxExpectedStatusItems {
		return nil, errors.New("has too many items")
	}
	set := make(statusSet, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		lo, hi, isRange := strings.Cut(p, "-")
		a, err := parseStatusCode(lo)
		if err != nil {
			return nil, err
		}
		b := a
		if isRange {
			if b, err = parseStatusCode(hi); err != nil {
				return nil, err
			}
			if b < a {
				return nil, errors.New("has a range whose end is lower than its start")
			}
		}
		set = append(set, statusRange{a, b})
	}
	return set, nil
}

func parseStatusCode(s string) (int, error) {
	s = strings.TrimSpace(s)
	if len(s) != 3 {
		return 0, errors.New(`must look like "200", "200-299" or "200,204,301-302"`)
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < minHTTPStatus || n > maxHTTPStatus {
		return 0, errors.New("must only contain HTTP status codes between 100 and 599")
	}
	return n, nil
}

// Contains reports whether code matches the set.
func (s statusSet) Contains(code int) bool {
	for _, r := range s {
		if code >= r.lo && code <= r.hi {
			return true
		}
	}
	return false
}

// String returns the canonical form (no spaces), stored in the database.
func (s statusSet) String() string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(r.lo))
		if r.hi != r.lo {
			b.WriteByte('-')
			b.WriteString(strconv.Itoa(r.hi))
		}
	}
	return b.String()
}
