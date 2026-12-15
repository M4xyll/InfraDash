package ipam

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Subnet field limits.
const (
	maxNameLength        = 128
	maxDescriptionLength = 4096
	maxDNSServers        = 8
	minVLAN              = 1
	maxVLAN              = 4094
)

// validateCIDR parses and normalises a subnet CIDR, enforcing the size limits
// (IPv4 ≥ /8, IPv6 ≥ /32) so usage and iteration stay meaningful.
func validateCIDR(v *httpx.Validator, raw string) (netip.Prefix, bool) {
	if strings.TrimSpace(raw) == "" {
		v.Add("cidr", "is required")
		return netip.Prefix{}, false
	}
	p, err := parsePrefix(raw)
	if err != nil {
		v.Add("cidr", "must be a valid CIDR such as 192.0.2.0/24 or 2001:db8::/48")
		return netip.Prefix{}, false
	}
	if p.Bits() < minBits(p) {
		v.Add("cidr", fmt.Sprintf("must be at least a /%d for IPv%d", minBits(p), ipVersion(p.Addr())))
		return netip.Prefix{}, false
	}
	return p, true
}

// validateGateway checks that the gateway is a usable host address of p and
// returns its canonical form.
func validateGateway(v *httpx.Validator, p netip.Prefix, raw *string) *string {
	if raw == nil {
		return nil
	}
	a, err := parseAddr(*raw)
	if err != nil {
		v.Add("gateway", "must be a valid IP address")
		return nil
	}
	if !usableRange(p).contains(a) {
		v.Add("gateway", "must be a usable host address inside the subnet")
		return nil
	}
	s := a.String()
	return &s
}

// validateDNSServers checks and canonicalises the DNS server list (any
// family, de-duplicated, order kept).
func validateDNSServers(v *httpx.Validator, raw []string) []string {
	out := make([]string, 0, len(raw))
	if len(raw) > maxDNSServers {
		v.Add("dns_servers", fmt.Sprintf("must contain at most %d addresses", maxDNSServers))
		return out
	}
	seen := map[string]bool{}
	for _, s := range raw {
		a, err := parseAddr(s)
		if err != nil {
			v.Add("dns_servers", "must contain valid IP addresses")
			return out
		}
		if c := a.String(); !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// validateVLAN checks an optional 802.1Q VLAN id.
func validateVLAN(v *httpx.Validator, id *int) {
	if id != nil {
		v.IntBetween("vlan_id", *id, minVLAN, maxVLAN)
	}
}

// validateOptionalUUID checks an optional reference and normalises "" to nil.
func validateOptionalUUID(v *httpx.Validator, field string, id *string) *string {
	if id == nil {
		return nil
	}
	s := strings.ToLower(strings.TrimSpace(*id))
	if s == "" {
		return nil
	}
	v.UUID(field, s, false)
	return &s
}

// validateText checks a free-text field.
func validateText(v *httpx.Validator, field, value string, max int, multiline bool) string {
	value = strings.TrimSpace(value)
	v.MaxLen(field, value, max)
	v.NoControlChars(field, value, multiline)
	return value
}

// subnetFieldsFromCreate validates a creation request.
func subnetFieldsFromCreate(in *subnetCreateRequest) (subnetFields, netip.Prefix, error) {
	v := httpx.NewValidator()
	p, ok := validateCIDR(v, in.CIDR)
	f := subnetFields{
		Name:            validateText(v, "name", in.Name, maxNameLength, false),
		Description:     validateText(v, "description", in.Description, maxDescriptionLength, true),
		LocationID:      validateOptionalUUID(v, "location_id", in.LocationID),
		RoutedToAssetID: validateOptionalUUID(v, "routed_to_asset_id", in.RoutedToAssetID),
		VLANID:          in.VLANID,
		DNSServers:      validateDNSServers(v, in.DNSServers),
		IsPublic:        in.IsPublic,
		Tags:            v.Tags("tags", in.Tags),
	}
	validateVLAN(v, in.VLANID)
	if ok {
		f.CIDR = p.String()
		f.Gateway = validateGateway(v, p, in.Gateway)
	}
	if f.Tags == nil {
		f.Tags = []string{}
	}
	return f, p, v.Err()
}

// applySubnetPatch validates in and applies it on top of cur (the stored
// values). It returns the names of the fields present in the patch.
func applySubnetPatch(cur subnetFields, in *subnetPatchRequest) (subnetFields, []string, error) {
	v := httpx.NewValidator()
	p, err := parsePrefix(cur.CIDR)
	if err != nil {
		return cur, nil, fmt.Errorf("ipam: stored cidr %q: %w", cur.CIDR, err)
	}
	changed := []string{}
	f := cur
	if in.CIDR != nil {
		np, perr := parsePrefix(*in.CIDR)
		if perr != nil || np != p {
			v.Add("cidr", "cannot be changed; create a new subnet instead")
		}
	}
	if in.Name != nil {
		f.Name = validateText(v, "name", *in.Name, maxNameLength, false)
		changed = append(changed, "name")
	}
	if in.Description != nil {
		f.Description = validateText(v, "description", *in.Description, maxDescriptionLength, true)
		changed = append(changed, "description")
	}
	if in.LocationID.Set {
		f.LocationID = validateOptionalUUID(v, "location_id", in.LocationID.Value)
		changed = append(changed, "location_id")
	}
	if in.RoutedToAssetID.Set {
		f.RoutedToAssetID = validateOptionalUUID(v, "routed_to_asset_id", in.RoutedToAssetID.Value)
		changed = append(changed, "routed_to_asset_id")
	}
	if in.VLANID.Set {
		f.VLANID = in.VLANID.Value
		validateVLAN(v, f.VLANID)
		changed = append(changed, "vlan_id")
	}
	if in.Gateway.Set {
		f.Gateway = validateGateway(v, p, in.Gateway.Value)
		changed = append(changed, "gateway")
	}
	if in.DNSServers.Set {
		var raw []string
		if in.DNSServers.Value != nil {
			raw = *in.DNSServers.Value
		}
		f.DNSServers = validateDNSServers(v, raw)
		changed = append(changed, "dns_servers")
	}
	if in.IsPublic != nil {
		f.IsPublic = *in.IsPublic
		changed = append(changed, "is_public")
	}
	if in.Tags.Set {
		var raw []string
		if in.Tags.Value != nil {
			raw = *in.Tags.Value
		}
		if f.Tags = v.Tags("tags", raw); f.Tags == nil {
			f.Tags = []string{}
		}
		changed = append(changed, "tags")
	}
	return f, changed, v.Err()
}
