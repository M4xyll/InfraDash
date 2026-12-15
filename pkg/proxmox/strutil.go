package proxmox

import (
	"net"
	"sort"
	"strings"
)

// splitList splits a Proxmox list value on any of the given separators,
// trimming entries, dropping empty ones and duplicates (first occurrence wins).
// The result is never nil.
func splitList(s, seps string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return strings.ContainsRune(seps, r) || r == ' ' || r == '\t' || r == '\n'
	})
	out := make([]string, 0, len(fields))
	seen := make(map[string]struct{}, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if _, dup := seen[f]; dup {
			continue
		}
		seen[f] = struct{}{}
		out = append(out, f)
	}
	return out
}

// splitTags parses a tag list. Proxmox stores tags separated by ';' but also
// accepts ',' and spaces on input.
func splitTags(s string) []string { return splitList(s, ";,") }

// splitContent parses a storage content list ("images,rootdir").
func splitContent(s string) []string { return splitList(s, ",;") }

// normalizeMAC returns a 48-bit MAC in lower-case colon form, or "" when s is
// not a usable unicast-format address (malformed or all zeros).
func normalizeMAC(s string) string {
	hw, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil || len(hw) != 6 {
		return ""
	}
	zero := true
	for _, b := range hw {
		if b != 0 {
			zero = false
			break
		}
	}
	if zero {
		return ""
	}
	return hw.String()
}

// appendUnique appends v to list when it is non-empty and not already present.
func appendUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, existing := range list {
		if existing == v {
			return list
		}
	}
	return append(list, v)
}

// sortedKeys returns the keys of m in ascending order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// cloneStrings returns a non-nil copy of s.
func cloneStrings(s []string) []string {
	out := make([]string, len(s))
	copy(out, s)
	return out
}
