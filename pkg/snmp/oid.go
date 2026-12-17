package snmp

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	// maxOIDArcs is the SMI limit on sub-identifiers (RFC 2578 §3.5).
	maxOIDArcs = 128
	// maxOIDContent bounds an encoded OID: 128 arcs of at most 5 octets each.
	maxOIDContent = maxOIDArcs * 5
	// maxFirstSubID is the largest first sub-identifier: 2*40 + MaxUint32.
	maxFirstSubID = 80 + math.MaxUint32
)

var errBadOID = errors.New("snmp: invalid OID")

// parseOID parses a dotted OID (one optional leading dot). It only accepts the
// canonical form (no empty arcs, no leading zeros, arcs within uint32) so the
// dotted string we hand back for a varbind is exactly the one requested.
func parseOID(s string) ([]uint32, error) {
	s = strings.TrimPrefix(s, ".")
	if s == "" {
		return nil, fmt.Errorf("%w: empty", errBadOID)
	}
	if len(s) > maxOIDArcs*11 {
		return nil, fmt.Errorf("%w: too long", errBadOID)
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return nil, fmt.Errorf("%w: needs at least two arcs", errBadOID)
	}
	if len(parts) > maxOIDArcs {
		return nil, fmt.Errorf("%w: more than %d arcs", errBadOID, maxOIDArcs)
	}
	arcs := make([]uint32, len(parts))
	for i, p := range parts {
		if p == "" {
			return nil, fmt.Errorf("%w: empty arc %d", errBadOID, i+1)
		}
		if len(p) > 1 && p[0] == '0' {
			return nil, fmt.Errorf("%w: arc %d has a leading zero", errBadOID, i+1)
		}
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return nil, fmt.Errorf("%w: arc %d is not a decimal number", errBadOID, i+1)
			}
		}
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%w: arc %d is out of range", errBadOID, i+1)
		}
		arcs[i] = uint32(n)
	}
	// X.690 §8.19.4 packs the first two arcs in one sub-identifier, which is
	// only unambiguous with these bounds.
	if arcs[0] > 2 {
		return nil, fmt.Errorf("%w: first arc must be 0, 1 or 2", errBadOID)
	}
	if arcs[0] < 2 && arcs[1] > 39 {
		return nil, fmt.Errorf("%w: second arc must be below 40 under arc %d", errBadOID, arcs[0])
	}
	return arcs, nil
}

func formatOID(arcs []uint32) string {
	b := make([]byte, 0, len(arcs)*4)
	for i, a := range arcs {
		if i > 0 {
			b = append(b, '.')
		}
		b = strconv.AppendUint(b, uint64(a), 10)
	}
	return string(b)
}

// appendOIDContent encodes the content octets of an OID (arcs from parseOID).
func appendOIDContent(dst []byte, arcs []uint32) []byte {
	dst = appendBase128(dst, uint64(arcs[0])*40+uint64(arcs[1]))
	for _, a := range arcs[2:] {
		dst = appendBase128(dst, uint64(a))
	}
	return dst
}

func appendBase128(dst []byte, v uint64) []byte {
	var tmp [10]byte
	i := len(tmp) - 1
	tmp[i] = byte(v & 0x7f)
	for v >>= 7; v > 0; v >>= 7 {
		i--
		tmp[i] = byte(v&0x7f) | 0x80
	}
	return append(dst, tmp[i:]...)
}

// decodeOID turns OID content octets from the wire into the canonical dotted
// form, rejecting non-minimal sub-identifiers, overflowing arcs, truncation
// and more than maxOIDArcs arcs.
func decodeOID(b []byte) (string, error) {
	if len(b) == 0 {
		return "", fmt.Errorf("%w: empty OID", errMalformed)
	}
	if len(b) > maxOIDContent {
		return "", fmt.Errorf("%w: OID too long", errMalformed)
	}
	out := make([]byte, 0, len(b)*4)
	var v uint64
	arcs := 0
	atStart := true // at the first octet of a sub-identifier
	for _, c := range b {
		if atStart && c == 0x80 {
			return "", fmt.Errorf("%w: non-minimal OID sub-identifier", errMalformed)
		}
		atStart = false
		if v > maxFirstSubID {
			return "", fmt.Errorf("%w: OID arc overflow", errMalformed)
		}
		v = v<<7 | uint64(c&0x7f)
		if c&0x80 != 0 {
			continue
		}
		if arcs == 0 {
			a0, a1 := uint64(2), v-80
			if v < 40 {
				a0, a1 = 0, v
			} else if v < 80 {
				a0, a1 = 1, v-40
			}
			if a1 > math.MaxUint32 {
				return "", fmt.Errorf("%w: OID arc overflow", errMalformed)
			}
			out = strconv.AppendUint(out, a0, 10)
			out = append(out, '.')
			out = strconv.AppendUint(out, a1, 10)
			arcs = 2
		} else {
			if v > math.MaxUint32 {
				return "", fmt.Errorf("%w: OID arc overflow", errMalformed)
			}
			out = append(out, '.')
			out = strconv.AppendUint(out, v, 10)
			arcs++
		}
		if arcs > maxOIDArcs {
			return "", fmt.Errorf("%w: OID has more than %d arcs", errMalformed, maxOIDArcs)
		}
		v, atStart = 0, true
	}
	if !atStart {
		return "", fmt.Errorf("%w: truncated OID sub-identifier", errMalformed)
	}
	return string(out), nil
}

// oidLabel quotes a caller-supplied OID for an error message, bounded so a
// huge garbage input does not end up verbatim in logs.
func oidLabel(s string) string {
	const max = 64
	if len(s) > max {
		s = s[:max] + "…"
	}
	return strconv.Quote(s)
}
