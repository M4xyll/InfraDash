package proxmox

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// sizePattern matches the size syntax of Proxmox configs: a decimal number with
// an optional binary unit (K, M, G, T, P), optionally followed by "B" or "iB".
var sizePattern = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)\s*(?:([KMGTP])(?:I?B)?|B)?$`)

var sizeUnits = map[string]uint64{
	"":  1,
	"K": 1 << 10,
	"M": 1 << 20,
	"G": 1 << 30,
	"T": 1 << 40,
	"P": 1 << 50,
}

// ParseSize parses a Proxmox size ("32G", "512M", "1T", "100K", "1.5G" or a
// plain byte count) into bytes. Units are binary multiples (K = 1024) and
// case-insensitive; fractional results are rounded down to whole bytes.
func ParseSize(s string) (uint64, error) {
	if len(s) > 64 { // no legitimate size is that long; bounds big.Rat work
		return 0, fmt.Errorf("proxmox: invalid size (too long)")
	}
	m := sizePattern.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(s)))
	if m == nil {
		return 0, fmt.Errorf("proxmox: invalid size %q", s)
	}
	num, ok := new(big.Rat).SetString(m[1])
	if !ok {
		return 0, fmt.Errorf("proxmox: invalid size %q", s)
	}
	num.Mul(num, new(big.Rat).SetUint64(sizeUnits[m[2]]))
	bytes := new(big.Int).Quo(num.Num(), num.Denom()) // floor: value is non-negative
	if !bytes.IsUint64() {
		return 0, fmt.Errorf("proxmox: size %q overflows", s)
	}
	return bytes.Uint64(), nil
}

// parseSizeOrZero is ParseSize for best-effort fields.
func parseSizeOrZero(s string) uint64 {
	if s == "" {
		return 0
	}
	v, err := ParseSize(s)
	if err != nil {
		return 0
	}
	return v
}
