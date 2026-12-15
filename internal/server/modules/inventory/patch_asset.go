package inventory

import (
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/infradash/infradash/internal/server/httpx"
)

// fieldsFromCreate builds the normalised fields of a new asset. Malformed
// UUIDs and tags are recorded in v; value rules are checked afterwards by
// validateAssetFields.
func fieldsFromCreate(v *httpx.Validator, in *createAssetRequest) assetFields {
	f := assetFields{
		Kind:                  strings.TrimSpace(in.Kind),
		Subtype:               strings.TrimSpace(in.Subtype),
		ParentID:              parseUUIDField(v, "parent_id", in.ParentID),
		LocationID:            parseUUIDField(v, "location_id", in.LocationID),
		Name:                  strings.TrimSpace(in.Name),
		Hostname:              normalizeHostname(in.Hostname),
		Description:           strings.TrimSpace(in.Description),
		Tags:                  normalizeTags(v, in.Tags),
		Provider:              strings.TrimSpace(in.Provider),
		OS:                    strings.TrimSpace(in.OS),
		CPUModel:              strings.TrimSpace(in.CPUModel),
		CPUCores:              in.CPUCores,
		MemoryBytes:           in.MemoryBytes,
		DiskBytes:             in.DiskBytes,
		BandwidthCapacityMbps: in.BandwidthCapacityMbps,
		Hypervisor:            strings.TrimSpace(in.Hypervisor),
		Image:                 strings.TrimSpace(in.Image),
		Maintenance:           in.Maintenance,
		MonthlyCostCents:      in.MonthlyCostCents,
		Currency:              normalizeCurrency(in.Currency),
		ManagementURL:         strings.TrimSpace(in.ManagementURL),
		Attributes:            in.Attributes,
	}
	if f.Attributes == nil {
		f.Attributes = map[string]string{}
	}
	if f.Kind == "" {
		v.Add("kind", "is required")
	}
	return f
}

// assetPatch is the result of overlaying a PATCH body on the stored fields.
type assetPatch struct {
	Next    assetFields
	Changed map[string]bool // fields whose value differs from the stored one
}

// changed is a fieldFilter selecting the modified fields.
func (p *assetPatch) changed(field string) bool { return p.Changed[field] }

// changedList returns the modified field names, sorted (audit metadata).
func (p *assetPatch) changedList() []string {
	return slices.Sorted(maps.Keys(p.Changed))
}

// applyAssetPatch overlays in on cur. Absent fields keep their value; kind
// can only be repeated unchanged.
func applyAssetPatch(v *httpx.Validator, cur assetFields, in *updateAssetRequest) assetPatch {
	p := assetPatch{Next: cur, Changed: map[string]bool{}}
	n := &p.Next
	mark := func(field string, differs bool) {
		if differs {
			p.Changed[field] = true
		}
	}
	str := func(field string, dst *string, src *string, norm func(string) string) {
		if src != nil {
			val := norm(*src)
			mark(field, val != *dst)
			*dst = val
		}
	}
	num := func(field string, dst **int64, src nullable[int64]) {
		if src.Set {
			mark(field, !equalPtr(*dst, src.Value))
			*dst = src.Value
		}
	}
	ref := func(field string, dst **string, src nullable[string]) {
		if !src.Set {
			return
		}
		var val *string
		if src.Value != nil {
			if val = parseUUIDField(v, field, src.Value); val == nil {
				return
			}
		}
		mark(field, !equalPtr(*dst, val))
		*dst = val
	}

	if in.Kind != nil && strings.TrimSpace(*in.Kind) != cur.Kind {
		v.Add("kind", "is immutable")
	}
	str("subtype", &n.Subtype, in.Subtype, strings.TrimSpace)
	ref("parent_id", &n.ParentID, in.ParentID)
	ref("location_id", &n.LocationID, in.LocationID)
	str("name", &n.Name, in.Name, strings.TrimSpace)
	str("hostname", &n.Hostname, in.Hostname, normalizeHostname)
	str("description", &n.Description, in.Description, strings.TrimSpace)
	if in.Tags != nil {
		tags := normalizeTags(v, *in.Tags)
		mark("tags", !slices.Equal(tags, cur.Tags))
		n.Tags = tags
	}
	str("provider", &n.Provider, in.Provider, strings.TrimSpace)
	str("os", &n.OS, in.OS, strings.TrimSpace)
	str("cpu_model", &n.CPUModel, in.CPUModel, strings.TrimSpace)
	num("cpu_cores", &n.CPUCores, in.CPUCores)
	num("memory_bytes", &n.MemoryBytes, in.MemoryBytes)
	num("disk_bytes", &n.DiskBytes, in.DiskBytes)
	num("bandwidth_capacity_mbps", &n.BandwidthCapacityMbps, in.BandwidthCapacityMbps)
	str("hypervisor", &n.Hypervisor, in.Hypervisor, strings.TrimSpace)
	str("image", &n.Image, in.Image, strings.TrimSpace)
	if in.Maintenance != nil {
		mark("maintenance", *in.Maintenance != cur.Maintenance)
		n.Maintenance = *in.Maintenance
	}
	num("monthly_cost_cents", &n.MonthlyCostCents, in.MonthlyCostCents)
	str("currency", &n.Currency, in.Currency, normalizeCurrency)
	str("management_url", &n.ManagementURL, in.ManagementURL, strings.TrimSpace)
	if in.Attributes != nil {
		attrs := *in.Attributes
		if attrs == nil {
			attrs = map[string]string{}
		}
		mark("attributes", !maps.Equal(attrs, cur.Attributes))
		n.Attributes = attrs
	}
	return p
}

// parseUUIDField normalises an optional UUID body field (nil when absent or
// invalid; invalid values are recorded in v).
func parseUUIDField(v *httpx.Validator, field string, s *string) *string {
	if s == nil {
		return nil
	}
	id, err := uuid.Parse(strings.TrimSpace(*s))
	if err != nil {
		v.Add(field, "must be a valid UUID")
		return nil
	}
	out := id.String()
	return &out
}

// normalizeTags validates and normalises tags, never returning nil.
func normalizeTags(v *httpx.Validator, tags []string) []string {
	out := v.Tags("tags", tags)
	if out == nil {
		return []string{}
	}
	return out
}

func normalizeCurrency(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
