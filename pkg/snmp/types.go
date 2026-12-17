package snmp

import (
	"fmt"
	"strconv"
)

// Type is the ASN.1/SNMP tag of a varbind value.
type Type byte

// Value types (RFC 2578 / RFC 3416).
const (
	Integer          Type = 0x02
	OctetString      Type = 0x04
	Null             Type = 0x05
	ObjectIdentifier Type = 0x06
	IPAddress        Type = 0x40
	Counter32        Type = 0x41
	Gauge32          Type = 0x42
	TimeTicks        Type = 0x43
	Opaque           Type = 0x44
	Counter64        Type = 0x46
	NoSuchObject     Type = 0x80
	NoSuchInstance   Type = 0x81
	EndOfMibView     Type = 0x82
)

var typeNames = map[Type]string{
	Integer:          "Integer",
	OctetString:      "OctetString",
	Null:             "Null",
	ObjectIdentifier: "ObjectIdentifier",
	IPAddress:        "IPAddress",
	Counter32:        "Counter32",
	Gauge32:          "Gauge32",
	TimeTicks:        "TimeTicks",
	Opaque:           "Opaque",
	Counter64:        "Counter64",
	NoSuchObject:     "NoSuchObject",
	NoSuchInstance:   "NoSuchInstance",
	EndOfMibView:     "EndOfMibView",
}

// String returns the SMI name of the type, or its tag for unknown types.
func (t Type) String() string {
	if n, ok := typeNames[t]; ok {
		return n
	}
	return fmt.Sprintf("Type(0x%02x)", byte(t))
}

// Varbind is one object returned by Get.
type Varbind struct {
	OID  string // dotted, no leading dot: "1.3.6.1.2.1.1.3.0"
	Type Type
	// Value is int64 (Integer), uint64 (Counter32/Gauge32/TimeTicks/Counter64),
	// []byte (OctetString/Opaque, and the raw content of unknown types),
	// string (ObjectIdentifier dotted / IPAddress dotted quad) or nil
	// (Null/NoSuchObject/NoSuchInstance/EndOfMibView).
	Value any
}

// maxDecimalLen bounds the textual numbers Number accepts; real PDUs send a
// handful of characters, anything longer is not a reading.
const maxDecimalLen = 64

// Number returns the value as a float64 for numeric types, and for an
// OctetString holding a plain decimal number (some PDUs report "123.4").
// ok is false otherwise (NoSuchObject, NoSuchInstance, non-numeric).
func (v Varbind) Number() (float64, bool) {
	switch v.Type {
	case Integer:
		if x, ok := v.Value.(int64); ok {
			return float64(x), true
		}
	case Counter32, Gauge32, TimeTicks, Counter64:
		if x, ok := v.Value.(uint64); ok {
			return float64(x), true
		}
	case OctetString:
		if b, ok := v.Value.([]byte); ok {
			return parseDecimal(b)
		}
	}
	return 0, false
}

// parseDecimal accepts only [+-]digits[.digits] (surrounding blanks and NUL
// padding allowed). strconv.ParseFloat alone would also accept exponents, hex
// floats, "Inf", "NaN" and underscores, none of which a PDU means as a reading.
func parseDecimal(b []byte) (float64, bool) {
	start, end := 0, len(b)
	for start < end && isBlank(b[start]) {
		start++
	}
	for end > start && isBlank(b[end-1]) {
		end--
	}
	s := b[start:end]
	if len(s) == 0 || len(s) > maxDecimalLen {
		return 0, false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i++
	}
	digits, dots := 0, 0
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			digits++
		case c == '.':
			dots++
			if dots > 1 {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	if digits == 0 {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(s), 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func isBlank(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == 0
}
