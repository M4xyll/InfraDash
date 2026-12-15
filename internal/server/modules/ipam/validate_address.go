package ipam

import (
	"errors"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Address field limits.
const (
	maxInterfaceNameLength = 64
	maxDNSNameLength       = 253
)

var (
	dnsLabelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	bareMACRe  = regexp.MustCompile(`^[0-9a-fA-F]{12}$|^[0-9a-fA-F]{16}$`)

	errInvalidMAC = errors.New("invalid MAC address")
)

// normalizeMAC accepts EUI-48/EUI-64 addresses written with colons, hyphens,
// Cisco dots or no separator, and returns the lower-case colon form.
func normalizeMAC(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if bareMACRe.MatchString(s) {
		var b strings.Builder
		for i := 0; i < len(s); i += 2 {
			if i > 0 {
				b.WriteByte(':')
			}
			b.WriteString(s[i : i+2])
		}
		s = b.String()
	}
	hw, err := net.ParseMAC(s)
	if err != nil || (len(hw) != 6 && len(hw) != 8) {
		return "", errInvalidMAC
	}
	return hw.String(), nil
}

// normalizeDNSName lower-cases a host name, drops a trailing root dot and
// checks the LDH syntax (RFC 1123 labels, 253 characters max).
func normalizeDNSName(s string) (string, bool) {
	s = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
	if s == "" {
		return "", true
	}
	if len(s) > maxDNSNameLength {
		return "", false
	}
	for _, label := range strings.Split(s, ".") {
		if !dnsLabelRe.MatchString(label) {
			return "", false
		}
	}
	return s, true
}

// validateAddress parses and canonicalises the host address.
func validateAddress(v *httpx.Validator, raw string) (string, int) {
	if strings.TrimSpace(raw) == "" {
		v.Add("address", "is required")
		return "", 0
	}
	a, err := parseAddr(raw)
	if err != nil {
		v.Add("address", "must be a valid IP address without prefix length")
		return "", 0
	}
	return a.String(), ipVersion(a)
}

func validateDNSName(v *httpx.Validator, raw string) string {
	s, ok := normalizeDNSName(raw)
	v.Check(ok, "dns_name", "must be a valid host name (letters, digits, hyphens and dots)")
	return s
}

func validateMAC(v *httpx.Validator, raw string) string {
	s, err := normalizeMAC(raw)
	v.Check(err == nil, "mac", "must be a valid MAC address such as aa:bb:cc:dd:ee:ff")
	return s
}

// checkAddressRules enforces the cross-field rules of an address row.
func checkAddressRules(v *httpx.Validator, f *addressFields) {
	v.OneOf("status", f.Status, ipStatuses...)
	if f.Status == statusAssigned && f.AssetID == nil {
		v.Add("asset_id", "is required for assigned addresses")
	}
	if f.IsPrimary && f.AssetID == nil {
		v.Add("is_primary", "requires an asset")
	}
	if f.ReservedUntil != nil && f.Status != statusReserved {
		v.Add("reserved_until", "is only allowed for reserved addresses")
	}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// addressFieldsFromCreate validates a creation request.
func addressFieldsFromCreate(in *addressCreateRequest) (addressFields, error) {
	v := httpx.NewValidator()
	f := addressFields{
		Status:        strings.TrimSpace(in.Status),
		AssetID:       validateOptionalUUID(v, "asset_id", in.AssetID),
		InterfaceName: validateText(v, "interface_name", in.InterfaceName, maxInterfaceNameLength, false),
		IsPrimary:     in.IsPrimary,
		DNSName:       validateDNSName(v, in.DNSName),
		MAC:           validateMAC(v, in.MAC),
		Description:   validateText(v, "description", in.Description, maxDescriptionLength, true),
		ReservedUntil: utcPtr(in.ReservedUntil),
		Source:        sourceManual,
	}
	f.Address, f.Version = validateAddress(v, in.Address)
	checkAddressRules(v, &f)
	return f, v.Err()
}

// addressFieldsFromAllocate validates an allocation request (the address is
// picked later, inside the transaction).
func addressFieldsFromAllocate(in *allocateRequest) (addressFields, error) {
	v := httpx.NewValidator()
	f := addressFields{
		Status:      strings.TrimSpace(in.Status),
		AssetID:     validateOptionalUUID(v, "asset_id", in.AssetID),
		IsPrimary:   in.IsPrimary,
		DNSName:     validateDNSName(v, in.DNSName),
		Description: validateText(v, "description", in.Description, maxDescriptionLength, true),
		Source:      sourceManual,
	}
	v.OneOf("status", f.Status, statusAssigned, statusReserved)
	checkAddressRules(v, &f)
	return f, v.Err()
}

// applyAddressPatch validates in against the stored row cur and returns the
// merged values and the names of the fields present in the patch.
//
// Discovered rows (source agent/proxmox) belong to discovery: they can only be
// edited when the same patch converts them to manual (source="manual"),
// otherwise the next report would silently overwrite the user's changes.
// Derived values follow the row: reserved_until is dropped when the status
// leaves "reserved" and is_primary when the asset is removed, unless the
// patch sets them explicitly (then the rules reject the combination).
func applyAddressPatch(cur addressFields, in *addressPatchRequest) (addressFields, []string, error) {
	v := httpx.NewValidator()
	f := cur
	changed := []string{}
	if in.Source != nil {
		if *in.Source != sourceManual {
			v.Add("source", "can only be set to manual")
		} else if cur.Source != sourceManual {
			f.Source = sourceManual
			changed = append(changed, "source")
		}
	} else if cur.Source != sourceManual {
		v.Add("source", "discovered addresses can only be edited by converting them to manual (source: \"manual\")")
	}
	if in.Address != nil {
		f.Address, f.Version = validateAddress(v, *in.Address)
		changed = append(changed, "address")
	}
	if in.Status != nil {
		f.Status = strings.TrimSpace(*in.Status)
		changed = append(changed, "status")
	}
	if in.AssetID.Set {
		f.AssetID = validateOptionalUUID(v, "asset_id", in.AssetID.Value)
		changed = append(changed, "asset_id")
	}
	if in.InterfaceName != nil {
		f.InterfaceName = validateText(v, "interface_name", *in.InterfaceName, maxInterfaceNameLength, false)
		changed = append(changed, "interface_name")
	}
	if in.IsPrimary != nil {
		f.IsPrimary = *in.IsPrimary
		changed = append(changed, "is_primary")
	} else if f.AssetID == nil {
		f.IsPrimary = false
	}
	if in.DNSName != nil {
		f.DNSName = validateDNSName(v, *in.DNSName)
		changed = append(changed, "dns_name")
	}
	if in.MAC != nil {
		f.MAC = validateMAC(v, *in.MAC)
		changed = append(changed, "mac")
	}
	if in.Description != nil {
		f.Description = validateText(v, "description", *in.Description, maxDescriptionLength, true)
		changed = append(changed, "description")
	}
	if in.ReservedUntil.Set {
		f.ReservedUntil = utcPtr(in.ReservedUntil.Value)
		changed = append(changed, "reserved_until")
	} else if f.Status != statusReserved {
		f.ReservedUntil = nil
	}
	checkAddressRules(v, &f)
	return f, changed, v.Err()
}
