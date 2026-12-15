package storage

import (
	"strings"

	"github.com/google/uuid"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Field limits shared by every resource of the module.
const (
	maxNameLength  = 128
	maxNotesLength = 4096
	maxShortText   = 128 // provider, schedule, retention
	maxPathLength  = 512 // endpoint, mountpoint
)

// checkName validates a required single-line name (already trimmed).
func checkName(v *httpx.Validator, field, value string) {
	v.LenBetween(field, value, 1, maxNameLength)
	v.NoControlChars(field, value, false)
}

// checkText validates an optional single-line text.
func checkText(v *httpx.Validator, field, value string, max int) {
	v.MaxLen(field, value, max)
	v.NoControlChars(field, value, false)
}

// checkNotes validates free multi-line notes.
func checkNotes(v *httpx.Validator, field, value string) {
	v.MaxLen(field, value, maxNotesLength)
	v.NoControlChars(field, value, true)
}

// normUUID validates an optional UUID and returns its canonical form (nil
// stays nil, so callers can keep "no reference" semantics).
func normUUID(v *httpx.Validator, field string, id *string) *string {
	if id == nil {
		return nil
	}
	u, err := uuid.Parse(strings.TrimSpace(*id))
	if err != nil {
		v.Add(field, "must be a valid UUID")
		return id
	}
	s := u.String()
	return &s
}

// normRequiredUUID validates a required UUID and returns its canonical form.
func normRequiredUUID(v *httpx.Validator, field, id string) string {
	if strings.TrimSpace(id) == "" {
		v.Add(field, "is required")
		return id
	}
	return *normUUID(v, field, &id)
}

// checkBytes validates a non-negative byte count.
func checkBytes(v *httpx.Validator, field string, value int64) {
	v.Check(value >= 0, field, "must not be negative")
}
