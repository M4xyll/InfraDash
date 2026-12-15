package storage

import (
	"regexp"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

const maxContentItems = 16

// contentRe matches a pool content kind (Proxmox: images, rootdir, backup,
// iso, vztmpl, snippets, import...).
var contentRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// validatePool normalises and validates the full state of a manual pool.
// totalMissing is true on create when total_bytes was not sent.
func validatePool(f *poolFields, totalMissing bool) error {
	v := httpx.NewValidator()
	if totalMissing {
		v.Add("total_bytes", "is required")
	}
	f.Name = strings.TrimSpace(f.Name)
	checkName(v, "name", f.Name)
	v.OneOf("type", f.Type, poolTypes...)
	f.AssetID = normUUID(v, "asset_id", f.AssetID)
	f.LocationID = normUUID(v, "location_id", f.LocationID)
	checkBytes(v, "total_bytes", f.TotalBytes)
	checkBytes(v, "used_bytes", f.UsedBytes)
	if f.TotalBytes >= 0 && f.UsedBytes > f.TotalBytes {
		v.Add("used_bytes", "must not exceed total_bytes")
	}
	f.Content = normContent(v, "content", f.Content)
	checkNotes(v, "notes", f.Notes)
	return v.Err()
}

// validateDiscoveredPoolPatch validates a PATCH of a discovered pool: only
// location_id and notes are accepted, every other present field is a 422.
func validateDiscoveredPoolPatch(in *updatePoolRequest, f *poolFields) error {
	v := httpx.NewValidator()
	for _, field := range in.lockedFields() {
		v.Add(field, "cannot be changed on a discovered pool (only location_id and notes are editable)")
	}
	f.LocationID = normUUID(v, "location_id", f.LocationID)
	checkNotes(v, "notes", f.Notes)
	return v.Err()
}

// normContent lower-cases, validates and de-duplicates content kinds.
func normContent(v *httpx.Validator, field string, in []string) []string {
	out := make([]string, 0, len(in))
	if len(in) > maxContentItems {
		v.Add(field, "must contain at most 16 entries")
		return out
	}
	seen := map[string]bool{}
	for _, c := range in {
		c = strings.ToLower(strings.TrimSpace(c))
		if !contentRe.MatchString(c) {
			v.Add(field, "entries must be 1-32 characters of a-z, 0-9, '_' or '-'")
			return out
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// validateAllocation normalises and validates an allocation. sizeMissing is
// true on create when size_bytes was not sent.
func validateAllocation(f *allocationFields, sizeMissing bool) error {
	v := httpx.NewValidator()
	f.PoolID = normRequiredUUID(v, "pool_id", f.PoolID)
	f.AssetID = normUUID(v, "asset_id", f.AssetID)
	f.Name = strings.TrimSpace(f.Name)
	checkText(v, "name", f.Name, maxNameLength)
	if sizeMissing {
		v.Add("size_bytes", "is required")
	}
	checkBytes(v, "size_bytes", f.SizeBytes)
	checkNotes(v, "notes", f.Notes)
	return v.Err()
}
