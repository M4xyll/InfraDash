package integrations

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// maxMessageLen bounds the messages stored in last_error and returned by
// test/sync.
const maxMessageLen = 500

// redactedMarker replaces secret values found in messages.
const redactedMarker = "[REDACTED]"

// minRedactLen avoids redacting short, common substrings (a 1-3 character
// secret would make every message unreadable while protecting nothing).
const minRedactLen = 4

// errRunnerPanic replaces the panic of a provider (details are logged).
var errRunnerPanic = errors.New("integrations: runner panicked")

// publicError carries a message that is safe to show to users (it is stored
// in last_error) while keeping the internal cause for the server logs.
type publicError struct {
	msg   string
	cause error
}

func (e *publicError) Error() string { return e.msg }
func (e *publicError) Unwrap() error { return e.cause }

// logText renders err for the logs: the public message and its cause.
func logText(err error) string {
	var pe *publicError
	if errors.As(err, &pe) && pe.cause != nil {
		return pe.msg + ": " + pe.cause.Error()
	}
	return err.Error()
}

// publicMessage turns a runner error into a user-facing message. Database
// errors and panics are internal and replaced by a generic text; everything
// else (provider errors are written for users) is kept, minus secrets.
func publicMessage(err error, red redactor) string {
	var (
		pe  *publicError
		pgE *pgconn.PgError
		msg string
	)
	switch {
	case errors.As(err, &pe):
		msg = pe.msg
	case errors.Is(err, errRunnerPanic), errors.As(err, &pgE), errors.Is(err, pgx.ErrNoRows):
		msg = "Internal error (see the server logs)"
	default:
		msg = err.Error()
	}
	return cleanMessage(red.clean(msg))
}

// sanitizeResult redacts a runner's result and bounds its message.
func sanitizeResult(res apitypes.OKMessage, red redactor) apitypes.OKMessage {
	res.Message = cleanMessage(red.clean(res.Message))
	if res.Message == "" {
		res.Message = "Failed"
		if res.OK {
			res.Message = "OK"
		}
	}
	if res.Details != nil {
		res.Details = redactDetails(res.Details, red)
	}
	return res
}

// redactDetails redacts every string (values and keys) of a provider's
// details. A JSON round-trip first reduces any Go value (structs, typed maps)
// to plain JSON types so nothing escapes the walk; undecodable details are
// dropped.
func redactDetails(details map[string]any, red redactor) map[string]any {
	raw, err := json.Marshal(details)
	if err != nil {
		return nil
	}
	var plain map[string]any
	if err := json.Unmarshal(raw, &plain); err != nil {
		return nil
	}
	out, _ := redactValue(plain, red).(map[string]any)
	return out
}

// redactValue redacts every string of a plain JSON value.
func redactValue(v any, red redactor) any {
	switch x := v.(type) {
	case string:
		return red.clean(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[red.clean(k)] = redactValue(val, red)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redactValue(val, red)
		}
		return out
	}
	return v
}

// cleanMessage replaces control characters, collapses whitespace and
// truncates to maxMessageLen runes.
func cleanMessage(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxMessageLen {
		s = string([]rune(s)[:maxMessageLen-1]) + "…"
	}
	return s
}

// redactor removes secret values from text. Besides whole values it also
// looks for their lines, the value part of "Name: value" lines and long
// tokens, so that a multi-line secret (e.g. HTTP headers) quoted partially
// in an error is still caught.
type redactor struct {
	needles []string
}

func newRedactor(secretValues map[string]string) redactor {
	set := map[string]bool{}
	add := func(s string) {
		if s = strings.TrimSpace(s); len(s) >= minRedactLen {
			set[s] = true
		}
	}
	for _, val := range secretValues {
		add(val)
		for _, line := range strings.Split(val, "\n") {
			add(line)
			if _, after, ok := strings.Cut(line, ":"); ok {
				add(after)
			}
			for _, tok := range strings.Fields(line) {
				if len(tok) >= 8 {
					add(tok)
				}
			}
		}
	}
	needles := make([]string, 0, len(set))
	for s := range set {
		needles = append(needles, s)
	}
	// Longest first, so a value is replaced before its own substrings.
	sort.Slice(needles, func(i, j int) bool {
		if len(needles[i]) != len(needles[j]) {
			return len(needles[i]) > len(needles[j])
		}
		return needles[i] < needles[j]
	})
	return redactor{needles: needles}
}

func (r redactor) clean(s string) string {
	for _, n := range r.needles {
		if strings.Contains(s, n) {
			s = strings.ReplaceAll(s, n, redactedMarker)
		}
	}
	return s
}
