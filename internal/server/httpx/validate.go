package httpx

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Validator accumulates field errors. Usage:
//
//	v := httpx.NewValidator()
//	v.Required("name", in.Name)
//	v.MaxLen("name", in.Name, 128)
//	if err := v.Err(); err != nil { return err }
type Validator struct {
	errs map[string]string
}

func NewValidator() *Validator { return &Validator{errs: map[string]string{}} }

// Add records an error for field (first error per field wins).
func (v *Validator) Add(field, msg string) {
	if _, exists := v.errs[field]; !exists {
		v.errs[field] = msg
	}
}

// Check records msg for field when ok is false.
func (v *Validator) Check(ok bool, field, msg string) {
	if !ok {
		v.Add(field, msg)
	}
}

// Valid reports whether no error was recorded.
func (v *Validator) Valid() bool { return len(v.errs) == 0 }

// Err returns a 422 *Error when errors were recorded, else nil.
func (v *Validator) Err() error {
	if len(v.errs) == 0 {
		return nil
	}
	return Validation(v.errs)
}

func (v *Validator) Required(field, value string) {
	v.Check(strings.TrimSpace(value) != "", field, "is required")
}

func (v *Validator) MaxLen(field, value string, max int) {
	v.Check(utf8.RuneCountInString(value) <= max, field, fmt.Sprintf("must be at most %d characters", max))
}

func (v *Validator) LenBetween(field, value string, min, max int) {
	n := utf8.RuneCountInString(value)
	v.Check(n >= min && n <= max, field, fmt.Sprintf("must be between %d and %d characters", min, max))
}

func (v *Validator) OneOf(field, value string, allowed ...string) {
	for _, a := range allowed {
		if value == a {
			return
		}
	}
	v.Add(field, "must be one of: "+strings.Join(allowed, ", "))
}

func (v *Validator) IntBetween(field string, value, min, max int) {
	v.Check(value >= min && value <= max, field, fmt.Sprintf("must be between %d and %d", min, max))
}

func (v *Validator) Int64Min(field string, value, min int64) {
	v.Check(value >= min, field, fmt.Sprintf("must be at least %d", min))
}

// NoControlChars rejects ASCII control characters (except tab/newline when multiline).
func (v *Validator) NoControlChars(field, value string, multiline bool) {
	for _, r := range value {
		if r == 0x7f || (r < 0x20 && !(multiline && (r == '\n' || r == '\r' || r == '\t'))) {
			v.Add(field, "contains invalid characters")
			return
		}
	}
}

// Email performs a pragmatic syntactic email check.
func (v *Validator) Email(field, value string) {
	v.Check(emailRe.MatchString(value) && len(value) <= 254, field, "must be a valid email address")
}

// HTTPURL checks an absolute http(s) URL (empty allowed when optional).
func (v *Validator) HTTPURL(field, value string, optional bool) {
	if value == "" && optional {
		return
	}
	v.Check(IsHTTPURL(value), field, "must be an absolute http(s) URL")
}

// IP checks an IP address string.
func (v *Validator) IP(field, value string) {
	_, err := netip.ParseAddr(value)
	v.Check(err == nil, field, "must be a valid IP address")
}

// UUID checks a UUID string (empty allowed when optional).
func (v *Validator) UUID(field, value string, optional bool) {
	if value == "" && optional {
		return
	}
	v.Check(uuidRe.MatchString(strings.ToLower(value)), field, "must be a valid UUID")
}

// Tags validates a tag list: ≤ 32 tags, each 1–48 chars of [a-z0-9._:-].
// Returns the normalised (lower-cased, de-duplicated) list.
func (v *Validator) Tags(field string, tags []string) []string {
	if len(tags) > 32 {
		v.Add(field, "must contain at most 32 tags")
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if !tagRe.MatchString(t) {
			v.Add(field, "tags must be 1-48 characters of a-z, 0-9, '.', '_', ':' or '-'")
			return nil
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// IsHTTPURL reports whether s is an absolute http(s) URL with a host.
func IsHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

var (
	emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	uuidRe  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	tagRe   = regexp.MustCompile(`^[a-z0-9._:-]{1,48}$`)
)
