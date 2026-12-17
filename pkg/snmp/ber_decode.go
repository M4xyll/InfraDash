package snmp

import (
	"errors"
	"fmt"
	"net/netip"
)

// errMalformed wraps every decoding error. Messages carry tags, offsets and
// lengths only, never content octets: a response may echo the community.
var errMalformed = errors.New("snmp: malformed message")

// berReader walks TLVs inside b[pos:end]. Offsets are absolute in b so the v3
// code can locate msgAuthenticationParameters in the raw datagram.
type berReader struct {
	b   []byte
	pos int
	end int
}

// tlv locates one element: its tag and the absolute bounds of its content.
type tlv struct {
	tag        byte
	start, end int
}

func newReader(b []byte) *berReader { return &berReader{b: b, end: len(b)} }

func (r *berReader) more() bool { return r.pos < r.end }

// sub returns a reader over the content of t.
func (r *berReader) sub(t tlv) *berReader { return &berReader{b: r.b, pos: t.start, end: t.end} }

// content returns t's content octets, capacity-capped so an append by a caller
// can never scribble over the rest of the datagram.
func (r *berReader) content(t tlv) []byte { return r.b[t.start:t.end:t.end] }

func (r *berReader) next() (tlv, error) {
	if r.pos >= r.end {
		return tlv{}, fmt.Errorf("%w: missing element at offset %d", errMalformed, r.pos)
	}
	tag := r.b[r.pos]
	if tag&0x1f == 0x1f {
		return tlv{}, fmt.Errorf("%w: multi-octet tag at offset %d", errMalformed, r.pos)
	}
	p := r.pos + 1
	if p >= r.end {
		return tlv{}, fmt.Errorf("%w: truncated length at offset %d", errMalformed, p)
	}
	first := r.b[p]
	p++
	var l uint64
	if first < 0x80 {
		l = uint64(first)
	} else {
		n := int(first & 0x7f)
		// Indefinite lengths (0x80) are not allowed in SNMP; more than four
		// length octets cannot describe anything that fits in a datagram.
		if n == 0 || n > 4 {
			return tlv{}, fmt.Errorf("%w: unsupported length form at offset %d", errMalformed, p-1)
		}
		if n > r.end-p {
			return tlv{}, fmt.Errorf("%w: truncated length at offset %d", errMalformed, p)
		}
		for i := 0; i < n; i++ {
			l = l<<8 | uint64(r.b[p+i])
		}
		p += n
	}
	if l > uint64(r.end-p) {
		return tlv{}, fmt.Errorf("%w: length %d overruns its container at offset %d", errMalformed, l, p)
	}
	t := tlv{tag: tag, start: p, end: p + int(l)}
	r.pos = t.end
	return t, nil
}

func (r *berReader) expect(tag byte) (tlv, error) {
	t, err := r.next()
	if err != nil {
		return t, err
	}
	if t.tag != tag {
		return t, fmt.Errorf("%w: tag 0x%02x at offset %d, want 0x%02x", errMalformed, t.tag, t.start, tag)
	}
	return t, nil
}

func (r *berReader) readInt() (int64, error) {
	t, err := r.expect(tagInteger)
	if err != nil {
		return 0, err
	}
	return parseInt(r.content(t))
}

func (r *berReader) readOctets() ([]byte, error) {
	t, err := r.expect(tagOctetString)
	if err != nil {
		return nil, err
	}
	return r.content(t), nil
}

// parseInt decodes a two's complement INTEGER of at most 64 bits.
func parseInt(b []byte) (int64, error) {
	if len(b) == 0 {
		return 0, fmt.Errorf("%w: empty integer", errMalformed)
	}
	if len(b) > 8 {
		return 0, fmt.Errorf("%w: integer wider than 64 bits", errMalformed)
	}
	v := int64(int8(b[0])) // sign-extend from the first octet
	for _, c := range b[1:] {
		v = v<<8 | int64(c)
	}
	return v, nil
}

// parseUint decodes an unsigned application type. It is lenient about two
// common agent bugs: redundant leading zero octets, and a Counter32 >= 2^31
// sent without its leading zero (which would read as negative). The magnitude
// is what the agent meant in both cases.
func parseUint(b []byte) (uint64, error) {
	if len(b) == 0 {
		return 0, fmt.Errorf("%w: empty integer", errMalformed)
	}
	if len(b) > 9 {
		return 0, fmt.Errorf("%w: unsigned integer wider than 64 bits", errMalformed)
	}
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	if len(b) > 8 {
		return 0, fmt.Errorf("%w: unsigned integer wider than 64 bits", errMalformed)
	}
	var v uint64
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v, nil
}

// decodeValue converts a varbind value to its Go representation (see
// Varbind.Value). Byte slices are copied so results never alias the receive
// buffer.
func decodeValue(tag byte, b []byte) (any, error) {
	switch Type(tag) {
	case Integer:
		return parseInt(b)
	case Counter32, Gauge32, TimeTicks, Counter64:
		return parseUint(b)
	case ObjectIdentifier:
		return decodeOID(b)
	case IPAddress:
		if len(b) != 4 {
			return nil, fmt.Errorf("%w: IpAddress of %d octets", errMalformed, len(b))
		}
		return netip.AddrFrom4([4]byte(b)).String(), nil
	case Null, NoSuchObject, NoSuchInstance, EndOfMibView:
		// Content should be empty; tolerate junk rather than fail the
		// whole GET over a value that carries no information anyway.
		return nil, nil
	default:
		// OctetString, Opaque and types this client does not know: raw bytes.
		return append([]byte{}, b...), nil
	}
}
