package proxmox

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// propPair is one "key=value" element of a Proxmox property string.
type propPair struct {
	Key   string
	Value string
}

// propString is a parsed property string such as
// "local-lvm:vm-100-disk-0,iothread=1,size=32G". Order is preserved because
// some formats carry meaning in the first element (qemu "virtio=<mac>").
type propString []propPair

// parsePropString splits s on commas; an element without '=' is assigned to
// defaultKey (e.g. "file" for qemu disks, "volume" for LXC mount points).
func parsePropString(s, defaultKey string) propString {
	var out propString
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, found := strings.Cut(part, "=")
		if !found {
			out = append(out, propPair{Key: defaultKey, Value: part})
			continue
		}
		out = append(out, propPair{Key: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
	}
	return out
}

// get returns the value of the first element with key.
func (p propString) get(key string) (string, bool) {
	for _, kv := range p {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return "", false
}

// value returns the value of key or "".
func (p propString) value(key string) string {
	v, _ := p.get(key)
	return v
}

// configKey is a config key split into its alphabetic family and index
// ("scsi12" -> {"scsi", 12}); keys without index have Index -1.
type configKey struct {
	Name   string
	Family string
	Index  int
}

var indexedKeyPattern = regexp.MustCompile(`^([a-z]+)([0-9]+)$`)

func splitConfigKey(k string) configKey {
	m := indexedKeyPattern.FindStringSubmatch(k)
	if m == nil {
		return configKey{Name: k, Family: k, Index: -1}
	}
	idx, err := strconv.Atoi(m[2])
	if err != nil {
		return configKey{Name: k, Family: k, Index: -1}
	}
	return configKey{Name: k, Family: m[1], Index: idx}
}

// sortConfigKeys orders keys by family rank (families absent from rank go
// last, alphabetically) then numerically by index, so "scsi2" < "scsi10".
func sortConfigKeys(keys []string, rank map[string]int) {
	rankOf := func(family string) int {
		if r, ok := rank[family]; ok {
			return r
		}
		return len(rank)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := splitConfigKey(keys[i]), splitConfigKey(keys[j])
		if ra, rb := rankOf(a.Family), rankOf(b.Family); ra != rb {
			return ra < rb
		}
		if a.Family != b.Family {
			return a.Family < b.Family
		}
		return a.Index < b.Index
	})
}
