package snmp

import (
	"math"
	"testing"
)

func TestVarbindNumber(t *testing.T) {
	tests := []struct {
		name string
		vb   Varbind
		want float64
		ok   bool
	}{
		{"integer", Varbind{Type: Integer, Value: int64(-5)}, -5, true},
		{"gauge", Varbind{Type: Gauge32, Value: uint64(1234)}, 1234, true},
		{"counter32", Varbind{Type: Counter32, Value: uint64(math.MaxUint32)}, math.MaxUint32, true},
		{"counter64 max", Varbind{Type: Counter64, Value: uint64(math.MaxUint64)}, math.MaxUint64, true},
		{"timeticks", Varbind{Type: TimeTicks, Value: uint64(100)}, 100, true},
		{"decimal string", Varbind{Type: OctetString, Value: []byte("123.4")}, 123.4, true},
		{"padded string", Varbind{Type: OctetString, Value: []byte(" 42 \x00\x00")}, 42, true},
		{"negative string", Varbind{Type: OctetString, Value: []byte("-3")}, -3, true},
		{"plus string", Varbind{Type: OctetString, Value: []byte("+7.25")}, 7.25, true},
		{"trailing dot", Varbind{Type: OctetString, Value: []byte("12.")}, 12, true},
		{"leading dot", Varbind{Type: OctetString, Value: []byte(".5")}, 0.5, true},
		{"words", Varbind{Type: OctetString, Value: []byte("abc")}, 0, false},
		{"unit suffix", Varbind{Type: OctetString, Value: []byte("12 W")}, 0, false},
		{"exponent", Varbind{Type: OctetString, Value: []byte("1e3")}, 0, false},
		{"nan", Varbind{Type: OctetString, Value: []byte("NaN")}, 0, false},
		{"inf", Varbind{Type: OctetString, Value: []byte("Inf")}, 0, false},
		{"hex", Varbind{Type: OctetString, Value: []byte("0x10")}, 0, false},
		{"underscore", Varbind{Type: OctetString, Value: []byte("1_000")}, 0, false},
		{"two dots", Varbind{Type: OctetString, Value: []byte("1.2.3")}, 0, false},
		{"lone dot", Varbind{Type: OctetString, Value: []byte(".")}, 0, false},
		{"lone sign", Varbind{Type: OctetString, Value: []byte("-")}, 0, false},
		{"empty string", Varbind{Type: OctetString, Value: []byte{}}, 0, false},
		{"inner space", Varbind{Type: OctetString, Value: []byte("1 2")}, 0, false},
		{"too long", Varbind{Type: OctetString, Value: make65('1')}, 0, false},
		{"opaque", Varbind{Type: Opaque, Value: []byte("12")}, 0, false},
		{"no such instance", Varbind{Type: NoSuchInstance}, 0, false},
		{"no such object", Varbind{Type: NoSuchObject}, 0, false},
		{"null", Varbind{Type: Null}, 0, false},
		{"oid", Varbind{Type: ObjectIdentifier, Value: "1.3.6"}, 0, false},
		{"type/value mismatch", Varbind{Type: Integer, Value: uint64(3)}, 0, false},
	}
	for _, tt := range tests {
		got, ok := tt.vb.Number()
		if ok != tt.ok || got != tt.want {
			t.Errorf("%s: Number() = %v, %v; want %v, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func make65(c byte) []byte {
	b := make([]byte, maxDecimalLen+1)
	for i := range b {
		b[i] = c
	}
	return b
}

func TestTypeString(t *testing.T) {
	if Gauge32.String() != "Gauge32" || NoSuchInstance.String() != "NoSuchInstance" {
		t.Error("known type names")
	}
	if Type(0x47).String() != "Type(0x47)" {
		t.Errorf("unknown type = %s", Type(0x47))
	}
}
