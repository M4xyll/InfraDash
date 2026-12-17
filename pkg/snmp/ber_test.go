package snmp

import (
	"bytes"
	"encoding/hex"
	"errors"
	"math"
	"testing"
)

func mustHex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

func TestIntRoundTrip(t *testing.T) {
	tests := []struct {
		v    int64
		want string // full TLV, hex; empty = round trip only
	}{
		{0, "020100"},
		{1, "020101"},
		{-1, "0201ff"},
		{127, "02017f"},
		{128, "02020080"},
		{-128, "020180"},
		{-129, "0202ff7f"},
		{255, "020200ff"},
		{256, "02020100"},
		{math.MaxInt32, "02047fffffff"},
		{math.MinInt32, "020480000000"},
		{math.MaxInt64, "02087fffffffffffffff"},
		{math.MinInt64, "02088000000000000000"},
		{-4242424242, ""},
	}
	for _, tt := range tests {
		enc := appendInt(nil, tagInteger, tt.v)
		if tt.want != "" && hex.EncodeToString(enc) != tt.want {
			t.Errorf("appendInt(%d) = %x, want %s", tt.v, enc, tt.want)
		}
		r := newReader(enc)
		got, err := r.readInt()
		if err != nil || got != tt.v || r.more() {
			t.Errorf("readInt(%x) = %d, %v; want %d", enc, got, err, tt.v)
		}
	}
}

func TestUintRoundTrip(t *testing.T) {
	tests := []struct {
		v    uint64
		want string
	}{
		{0, "410100"},
		{127, "41017f"},
		{128, "41020080"},
		{1 << 31, "41050080000000"},
		{math.MaxUint32, "410500ffffffff"},
		{math.MaxUint64, "410900ffffffffffffffff"},
		{1 << 56, "41080100000000000000"},
	}
	for _, tt := range tests {
		enc := appendUint(nil, byte(Counter32), tt.v)
		if hex.EncodeToString(enc) != tt.want {
			t.Errorf("appendUint(%d) = %x, want %s", tt.v, enc, tt.want)
		}
		got, err := parseUint(enc[2:])
		if err != nil || got != tt.v {
			t.Errorf("parseUint(%x) = %d, %v; want %d", enc[2:], got, err, tt.v)
		}
	}
}

func TestParseIntegerEdgeCases(t *testing.T) {
	// A Counter32 sent without its leading zero must still read as unsigned.
	if v, err := parseUint(mustHex(t, "fffffffe")); err != nil || v != 4294967294 {
		t.Errorf("lenient Counter32 = %d, %v", v, err)
	}
	if v, err := parseUint(mustHex(t, "000000000000000001")); err != nil || v != 1 {
		t.Errorf("redundant zeros = %d, %v", v, err)
	}
	for _, bad := range []string{"", "01ffffffffffffffff", "00000000000000000000"} {
		if _, err := parseUint(mustHex(t, bad)); !errors.Is(err, errMalformed) {
			t.Errorf("parseUint(%s) err = %v, want malformed", bad, err)
		}
	}
	for _, bad := range []string{"", "000000000000000001"} {
		if _, err := parseInt(mustHex(t, bad)); !errors.Is(err, errMalformed) {
			t.Errorf("parseInt(%s) err = %v, want malformed", bad, err)
		}
	}
}

func TestLengthForms(t *testing.T) {
	for _, n := range []int{0, 1, 127, 128, 255, 256, 65535, 65536, 1 << 20} {
		content := bytes.Repeat([]byte{0xab}, n)
		enc := appendTLV(nil, tagOctetString, content)
		if got := headerLen(n); got != len(enc)-n {
			t.Errorf("headerLen(%d) = %d, encoder used %d", n, got, len(enc)-n)
		}
		r := newReader(enc)
		got, err := r.readOctets()
		if err != nil || !bytes.Equal(got, content) || r.more() {
			t.Errorf("length %d: round trip failed: %v", n, err)
		}
	}
	if got := hex.EncodeToString(appendLength(nil, 0x80)); got != "8180" {
		t.Errorf("appendLength(128) = %s", got)
	}
	if got := hex.EncodeToString(appendLength(nil, 0x1234)); got != "821234" {
		t.Errorf("appendLength(0x1234) = %s", got)
	}
	// Non-minimal long forms are tolerated: some agents emit them.
	r := newReader(mustHex(t, "04820003616263"))
	if got, err := r.readOctets(); err != nil || string(got) != "abc" {
		t.Errorf("non-minimal length: %q, %v", got, err)
	}
}

func TestReaderRejectsMalformed(t *testing.T) {
	tests := map[string]string{
		"empty":               "",
		"tag only":            "04",
		"indefinite length":   "0480616200",
		"five length octets":  "04850000000001",
		"truncated long form": "048200",
		"overrun":             "040561",
		"huge length":         "0484ffffffff61",
		"multi-octet tag":     "1f0100",
	}
	for name, h := range tests {
		r := newReader(mustHex(t, h))
		if _, err := r.next(); !errors.Is(err, errMalformed) {
			t.Errorf("%s: err = %v, want malformed", name, err)
		}
	}
	// A nested element must not overrun its container even if the buffer
	// continues.
	outer := mustHex(t, "3003040561626364656667")
	r := newReader(outer)
	seq, err := r.expect(tagSequence)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.sub(seq).next(); !errors.Is(err, errMalformed) {
		t.Errorf("inner overrun: err = %v", err)
	}
}

func TestDecodeValueTypes(t *testing.T) {
	tests := []struct {
		vb Varbind
	}{
		{Varbind{"1.3.6.1.2.1.1.3.0", TimeTicks, uint64(123456)}},
		{Varbind{"1.3.6.1.2.1.1.1.0", OctetString, []byte("Linux pdu")}},
		{Varbind{"1.3.6.1.2.1.1.2.0", ObjectIdentifier, "1.3.6.1.4.1.318.1.3.4.5"}},
		{Varbind{"1.3.6.1.2.1.4.20.1.1.10.0.0.1", IPAddress, "10.0.0.1"}},
		{Varbind{"1.3.6.1.2.1.2.2.1.10.1", Counter32, uint64(math.MaxUint32)}},
		{Varbind{"1.3.6.1.2.1.31.1.1.1.6.1", Counter64, uint64(math.MaxUint64)}},
		{Varbind{"1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.1", Gauge32, uint64(1500)}},
		{Varbind{"1.3.6.1.4.1.1.1", Integer, int64(-42)}},
		{Varbind{"1.3.6.1.4.1.1.2", Opaque, []byte{0x9f, 0x78, 0x04, 0x3f, 0x80, 0, 0}}},
		{Varbind{"1.3.6.1.4.1.1.3", Null, nil}},
		{Varbind{"1.3.6.1.4.1.1.4", NoSuchObject, nil}},
		{Varbind{"1.3.6.1.4.1.1.5", NoSuchInstance, nil}},
		{Varbind{"1.3.6.1.4.1.1.6", EndOfMibView, nil}},
	}
	for _, tt := range tests {
		enc := appendTestVarbind(t, nil, tt.vb)
		got, err := decodeVarbinds(newReader(enc))
		if err != nil || len(got) != 1 {
			t.Fatalf("%v: decode: %v", tt.vb, err)
		}
		g := got[0]
		if g.OID != tt.vb.OID || g.Type != tt.vb.Type {
			t.Errorf("got %s %v, want %s %v", g.OID, g.Type, tt.vb.OID, tt.vb.Type)
		}
		if b, ok := tt.vb.Value.([]byte); ok {
			if !bytes.Equal(g.Value.([]byte), b) {
				t.Errorf("%s: value %x, want %x", g.OID, g.Value, b)
			}
		} else if g.Value != tt.vb.Value {
			t.Errorf("%s: value %#v, want %#v", g.OID, g.Value, tt.vb.Value)
		}
	}
}

func TestDecodedBytesDoNotAliasBuffer(t *testing.T) {
	enc := appendTestVarbind(t, nil, Varbind{"1.3.6.1.2.1.1.1.0", OctetString, []byte("abc")})
	vbs, err := decodeVarbinds(newReader(enc))
	if err != nil {
		t.Fatal(err)
	}
	clear(enc)
	if string(vbs[0].Value.([]byte)) != "abc" {
		t.Error("decoded OctetString aliases the receive buffer")
	}
}

func TestDecodeValueRejectsBadIPAddress(t *testing.T) {
	if _, err := decodeValue(byte(IPAddress), []byte{1, 2, 3}); !errors.Is(err, errMalformed) {
		t.Errorf("err = %v", err)
	}
}
