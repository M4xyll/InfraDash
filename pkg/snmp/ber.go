package snmp

// BER tags used by SNMP messages. SNMP only uses the single-octet tag form.
const (
	tagInteger     = 0x02
	tagOctetString = 0x04
	tagNull        = 0x05
	tagOID         = 0x06
	tagSequence    = 0x30

	tagGetRequest = 0xa0
	tagResponse   = 0xa2
	tagReport     = 0xa8
)

// appendLength appends a definite length, short form below 128 and the
// minimal long form otherwise.
func appendLength(dst []byte, n int) []byte {
	switch {
	case n < 0x80:
		return append(dst, byte(n))
	case n <= 0xff:
		return append(dst, 0x81, byte(n))
	case n <= 0xffff:
		return append(dst, 0x82, byte(n>>8), byte(n))
	case n <= 0xffffff:
		return append(dst, 0x83, byte(n>>16), byte(n>>8), byte(n))
	default:
		return append(dst, 0x84, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
}

// headerLen is the size of the tag and length octets for n content octets.
// The v3 encoder uses it to locate msgAuthenticationParameters in the output.
func headerLen(n int) int {
	switch {
	case n < 0x80:
		return 2
	case n <= 0xff:
		return 3
	case n <= 0xffff:
		return 4
	case n <= 0xffffff:
		return 5
	default:
		return 6
	}
}

func appendTLV(dst []byte, tag byte, content []byte) []byte {
	dst = append(dst, tag)
	dst = appendLength(dst, len(content))
	return append(dst, content...)
}

// appendInt encodes v as a minimal two's complement INTEGER-like TLV.
func appendInt(dst []byte, tag byte, v int64) []byte {
	n := 1
	for n < 8 {
		// v fits in n octets when everything above bit 8n-1 is sign extension.
		if s := v >> (8*n - 1); s == 0 || s == -1 {
			break
		}
		n++
	}
	dst = append(dst, tag, byte(n))
	for i := n - 1; i >= 0; i-- {
		dst = append(dst, byte(v>>(8*i)))
	}
	return dst
}

// appendUint encodes an unsigned application type (Counter32, Gauge32,
// TimeTicks, Counter64). They share INTEGER's encoding, so a value whose top
// bit is set needs a leading zero octet to stay non-negative.
func appendUint(dst []byte, tag byte, v uint64) []byte {
	n := 1
	for n < 8 && v>>(8*n) != 0 {
		n++
	}
	pad := byte(v>>(8*(n-1)))&0x80 != 0
	l := n
	if pad {
		l++
	}
	dst = append(dst, tag, byte(l))
	if pad {
		dst = append(dst, 0)
	}
	for i := n - 1; i >= 0; i-- {
		dst = append(dst, byte(v>>(8*i)))
	}
	return dst
}
