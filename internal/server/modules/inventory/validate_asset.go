package inventory

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Asset field limits.
const (
	maxAssetNameLength     = 128
	maxHostnameLength      = 253
	maxHostnameLabelLength = 63
	maxDescriptionLength   = 4096
	maxProviderLength      = 128
	maxOSLength            = 128
	maxCPUModelLength      = 256
	maxHypervisorLength    = 64
	maxImageLength         = 512
	maxManagementURLLength = 2048
	maxAttributes          = 50
	maxAttributeKeyLength  = 64
	maxAttributeValueLen   = 1024
	maxInt32               = math.MaxInt32
)

// subtypes lists the allowed subtypes per kind ("" = unspecified is always
// accepted).
var subtypes = map[string][]string{
	kindServer:    {"dedicated", "baremetal", "nas", "backup", "other"},
	kindVM:        {"vps", "vds", "vm", "lxc"},
	kindContainer: {"docker", "podman", "other"},
}

var (
	currencyRe     = regexp.MustCompile(`^[A-Z]{3}$`)
	attributeKeyRe = regexp.MustCompile(`^[A-Za-z0-9 _.-]{1,64}$`)
)

// fieldFilter tells which fields must be validated: every field on create,
// only the changed ones on update (stored values written by discovery are not
// re-validated against the stricter user rules).
type fieldFilter func(field string) bool

func allFields(string) bool { return true }

// validateAssetFields records an error in v for every invalid field of f
// selected by only. Kind/parent placement is checked separately (it needs the
// database).
func validateAssetFields(v *httpx.Validator, f *assetFields, only fieldFilter) {
	if only("kind") {
		v.OneOf("kind", f.Kind, assetKinds...)
	}
	if only("subtype") && f.Subtype != "" {
		if allowed, ok := subtypes[f.Kind]; ok {
			v.OneOf("subtype", f.Subtype, allowed...)
		}
	}
	if only("name") {
		v.Required("name", f.Name)
		v.LenBetween("name", f.Name, 1, maxAssetNameLength)
		v.NoControlChars("name", f.Name, false)
	}
	if only("hostname") {
		v.Check(f.Hostname == "" || validHostname(f.Hostname), "hostname",
			fmt.Sprintf("must be a valid host name (at most %d characters, labels of letters, digits and '-')", maxHostnameLength))
	}
	if only("description") {
		v.MaxLen("description", f.Description, maxDescriptionLength)
		v.NoControlChars("description", f.Description, true)
	}
	singleLine := []struct {
		field, value string
		max          int
	}{
		{"provider", f.Provider, maxProviderLength},
		{"os", f.OS, maxOSLength},
		{"cpu_model", f.CPUModel, maxCPUModelLength},
		{"hypervisor", f.Hypervisor, maxHypervisorLength},
		{"image", f.Image, maxImageLength},
	}
	for _, s := range singleLine {
		if only(s.field) {
			v.MaxLen(s.field, s.value, s.max)
			v.NoControlChars(s.field, s.value, false)
		}
	}
	numbers := []struct {
		field string
		value *int64
		max   int64
	}{
		{"cpu_cores", f.CPUCores, maxInt32},
		{"memory_bytes", f.MemoryBytes, math.MaxInt64},
		{"disk_bytes", f.DiskBytes, math.MaxInt64},
		{"bandwidth_capacity_mbps", f.BandwidthCapacityMbps, maxInt32},
		{"monthly_cost_cents", f.MonthlyCostCents, maxInt32},
	}
	for _, n := range numbers {
		if only(n.field) && n.value != nil {
			v.Check(*n.value >= 0 && *n.value <= n.max, n.field, fmt.Sprintf("must be between 0 and %d", n.max))
		}
	}
	if only("currency") {
		v.Check(f.Currency == "" || currencyRe.MatchString(f.Currency), "currency",
			"must be a 3-letter ISO 4217 code")
	}
	if only("management_url") && f.ManagementURL != "" {
		v.MaxLen("management_url", f.ManagementURL, maxManagementURLLength)
		v.NoControlChars("management_url", f.ManagementURL, false)
		v.HTTPURL("management_url", f.ManagementURL, true)
	}
	if only("attributes") {
		validateAttributes(v, f.Attributes)
	}
}

// validateAttributes checks the user-defined custom fields.
func validateAttributes(v *httpx.Validator, attrs map[string]string) {
	if len(attrs) > maxAttributes {
		v.Add("attributes", fmt.Sprintf("must contain at most %d keys", maxAttributes))
		return
	}
	for k, val := range attrs {
		if !attributeKeyRe.MatchString(k) || strings.TrimSpace(k) == "" {
			v.Add("attributes", fmt.Sprintf("key %q must be 1-%d characters of letters, digits, space, '_', '.' or '-'",
				k, maxAttributeKeyLength))
			return
		}
		if utf8.RuneCountInString(val) > maxAttributeValueLen {
			v.Add("attributes", fmt.Sprintf("value of %q must be at most %d characters", k, maxAttributeValueLen))
			return
		}
		if !utf8.ValidString(val) || hasControlChars(val) {
			v.Add("attributes", fmt.Sprintf("value of %q contains invalid characters", k))
			return
		}
	}
}

// hasControlChars reports ASCII control characters other than tab/newline.
func hasControlChars(s string) bool {
	for _, r := range s {
		if r == 0x7f || (r < 0x20 && r != '\n' && r != '\r' && r != '\t') {
			return true
		}
	}
	return false
}

// validHostname checks an RFC 1123 host name: dot-separated labels of 1-63
// letters, digits and hyphens, not starting or ending with a hyphen.
func validHostname(h string) bool {
	if len(h) == 0 || len(h) > maxHostnameLength {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > maxHostnameLabelLength {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// normalizeHostname trims spaces and the root dot of a fully qualified name.
func normalizeHostname(h string) string {
	return strings.TrimSuffix(strings.TrimSpace(h), ".")
}

// checkPlacement validates the kind/parent rules given the parent's kind
// ("" when there is no parent).
func checkPlacement(v *httpx.Validator, kind string, hasParent bool, parentKind string) {
	switch kind {
	case kindServer:
		v.Check(!hasParent, "parent_id", "must be empty: a server cannot have a parent")
	case kindVM:
		if !hasParent {
			v.Add("parent_id", "is required: a vm must run on a server")
		} else {
			v.Check(parentKind == kindServer, "parent_id", "must be a server")
		}
	case kindContainer:
		if !hasParent {
			v.Add("parent_id", "is required: a container must run on a server or a vm")
		} else {
			v.Check(parentKind == kindServer || parentKind == kindVM, "parent_id", "must be a server or a vm")
		}
	}
}
