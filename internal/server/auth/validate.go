package auth

import (
	"regexp"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Field limits for user identities.
const (
	MinUsernameLength    = 3
	MaxUsernameLength    = 32
	MaxDisplayNameLength = 128
	MaxEmailLength       = 254
)

// Locales supported by the web client.
var Locales = []string{"en", "fr"}

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{3,32}$`)

// NormalizeEmail trims and lower-cases an email address. Emails are stored
// normalised so uniqueness and login lookups are case-insensitive.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail checks an already normalised email address.
func ValidateEmail(v *httpx.Validator, field, email string) {
	if email == "" {
		v.Add(field, "is required")
		return
	}
	v.NoControlChars(field, email, false)
	v.Email(field, email)
}

// ValidateUsername checks a username: 3-32 characters of [A-Za-z0-9._-].
// Usernames never contain "@", which lets login tell emails and usernames apart.
func ValidateUsername(v *httpx.Validator, field, username string) {
	v.Check(usernameRe.MatchString(username), field,
		"must be 3-32 characters of letters, digits, '.', '_' or '-'")
}

// ValidateDisplayName checks a (trimmed) display name; empty is allowed.
func ValidateDisplayName(v *httpx.Validator, field, name string) {
	v.MaxLen(field, name, MaxDisplayNameLength)
	v.NoControlChars(field, name, false)
}

// ValidateLocale checks a UI locale.
func ValidateLocale(v *httpx.Validator, field, locale string) {
	v.OneOf(field, locale, Locales...)
}
