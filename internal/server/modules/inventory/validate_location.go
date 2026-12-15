package inventory

import (
	"regexp"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Location field limits.
const (
	maxLocationNameLength    = 128
	maxLocationProviderLen   = 128
	maxLocationAddressLength = 512
	maxLocationCityLength    = 128
	maxLocationNotesLength   = 4096
)

var countryCodeRe = regexp.MustCompile(`^[A-Z]{2}$`)

// applyLocationRequest overlays the request on cur (nil fields unchanged),
// trimming and normalising values, and returns the result.
func applyLocationRequest(cur locationFields, in *locationRequest) locationFields {
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = strings.TrimSpace(*src)
		}
	}
	out := cur
	set(&out.Name, in.Name)
	set(&out.Kind, in.Kind)
	set(&out.Provider, in.Provider)
	set(&out.Address, in.Address)
	set(&out.City, in.City)
	set(&out.CountryCode, in.CountryCode)
	out.CountryCode = strings.ToUpper(out.CountryCode)
	if in.Notes != nil {
		// Notes are multi-line: only trailing/leading blank space is dropped.
		out.Notes = strings.TrimSpace(*in.Notes)
	}
	return out
}

// validateLocation checks every field of a location.
func validateLocation(f locationFields) error {
	v := httpx.NewValidator()
	v.Required("name", f.Name)
	v.LenBetween("name", f.Name, 1, maxLocationNameLength)
	v.NoControlChars("name", f.Name, false)
	if f.Kind == "" {
		v.Add("kind", "is required")
	} else {
		v.OneOf("kind", f.Kind, locationKinds...)
	}
	v.MaxLen("provider", f.Provider, maxLocationProviderLen)
	v.NoControlChars("provider", f.Provider, false)
	v.MaxLen("address", f.Address, maxLocationAddressLength)
	v.NoControlChars("address", f.Address, true)
	v.MaxLen("city", f.City, maxLocationCityLength)
	v.NoControlChars("city", f.City, false)
	v.Check(f.CountryCode == "" || countryCodeRe.MatchString(f.CountryCode),
		"country_code", "must be a 2-letter ISO 3166-1 code")
	v.MaxLen("notes", f.Notes, maxLocationNotesLength)
	v.NoControlChars("notes", f.Notes, true)
	return v.Err()
}

// changedLocationFields lists the fields that differ between a and b (audit).
func changedLocationFields(a, b locationFields) []string {
	out := []string{}
	add := func(name string, changed bool) {
		if changed {
			out = append(out, name)
		}
	}
	add("name", a.Name != b.Name)
	add("kind", a.Kind != b.Kind)
	add("provider", a.Provider != b.Provider)
	add("address", a.Address != b.Address)
	add("city", a.City != b.City)
	add("country_code", a.CountryCode != b.CountryCode)
	add("notes", a.Notes != b.Notes)
	return out
}
