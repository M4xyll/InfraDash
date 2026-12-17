package snmp

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestParseOIDValid(t *testing.T) {
	tests := map[string]string{
		"1.3.6.1.2.1.1.3.0":            "1.3.6.1.2.1.1.3.0",
		".1.3.6.1.2.1.1.3.0":           "1.3.6.1.2.1.1.3.0",
		"0.0":                          "0.0",
		"1.39":                         "1.39",
		"2.999.1":                      "2.999.1",
		"1.3.6.1.4.1.4294967295":       "1.3.6.1.4.1.4294967295",
		"2.4294967295":                 "2.4294967295",
		"1.3.6.1.4.1.318.1.1.26.9.4.3": "1.3.6.1.4.1.318.1.1.26.9.4.3",
	}
	for in, want := range tests {
		arcs, err := parseOID(in)
		if err != nil {
			t.Errorf("parseOID(%q): %v", in, err)
			continue
		}
		if got := formatOID(arcs); got != want {
			t.Errorf("parseOID(%q) = %s, want %s", in, got, want)
		}
	}
	long := "1.3" + strings.Repeat(".1", maxOIDArcs-2)
	if _, err := parseOID(long); err != nil {
		t.Errorf("128 arcs rejected: %v", err)
	}
}

func TestParseOIDInvalid(t *testing.T) {
	bad := []string{
		"", ".", "..1.3", "1", "1.3.", "1..3", "1.3.6.a", "1.3.-6", "1.3.+6",
		" 1.3.6", "1.3.6 ", "1.3.06", "3.1", "1.40", "0.40",
		"1.3.4294967296", "1.3.99999999999999999999",
		"1.3" + strings.Repeat(".1", maxOIDArcs-1),
		"１.３", // full-width digits
	}
	for _, in := range bad {
		if _, err := parseOID(in); !errors.Is(err, errBadOID) {
			t.Errorf("parseOID(%q) err = %v, want errBadOID", in, err)
		}
	}
}

func TestOIDEncoding(t *testing.T) {
	tests := map[string]string{
		"1.3.6.1.2.1.1.3.0":      "2b06010201010300",
		"1.3.6.1.4.1.318":        "2b06010401823e",
		"2.999.3":                "883703",
		"0.0":                    "00",
		"1.3.6.1.4.1.4294967295": "2b060104018fffffff7f",
		"2.4294967295":           "908080804f",
	}
	for oid, want := range tests {
		arcs, err := parseOID(oid)
		if err != nil {
			t.Fatal(err)
		}
		enc := appendOIDContent(nil, arcs)
		if hex.EncodeToString(enc) != want {
			t.Errorf("encode %s = %x, want %s", oid, enc, want)
		}
		got, err := decodeOID(enc)
		if err != nil || got != oid {
			t.Errorf("decode %x = %q, %v; want %s", enc, got, err, oid)
		}
	}
	long := "1.3" + strings.Repeat(".4294967295", maxOIDArcs-2)
	arcs, err := parseOID(long)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeOID(appendOIDContent(nil, arcs)); err != nil || got != long {
		t.Errorf("max-size OID round trip: %v", err)
	}
}

func TestDecodeOIDRejectsMalformed(t *testing.T) {
	tests := map[string]string{
		"empty":                 "",
		"non-minimal first":     "802b",
		"non-minimal later":     "2b8001",
		"truncated":             "2b06",
		"truncated last":        "2b0681",
		"arc above uint32":      "2b9080808000",
		"runaway continuation":  "2b" + strings.Repeat("ff", 20) + "7f",
		"first arc above range": "a0808080d000",
	}
	for name, h := range tests {
		b := mustHex(t, h)
		if name == "truncated" {
			b = append(b, 0x81) // continuation bit on the last octet
		}
		if _, err := decodeOID(b); !errors.Is(err, errMalformed) {
			t.Errorf("%s: err = %v, want malformed", name, err)
		}
	}
	tooMany := append([]byte{0x2b}, make([]byte, maxOIDArcs-1)...)
	if _, err := decodeOID(tooMany); !errors.Is(err, errMalformed) {
		t.Errorf("129 arcs accepted: %v", err)
	}
}

func TestParseRequest(t *testing.T) {
	_, canon, err := parseRequest([]string{".1.3.6.1.2.1.1.3.0", "1.3.6.1.2.1.1.1.0"})
	if err != nil || canon[0] != "1.3.6.1.2.1.1.3.0" || canon[1] != "1.3.6.1.2.1.1.1.0" {
		t.Errorf("parseRequest = %v, %v", canon, err)
	}
	if _, _, err := parseRequest(nil); err == nil {
		t.Error("empty request accepted")
	}
	many := make([]string, MaxOIDs+1)
	for i := range many {
		many[i] = "1.3.6.1"
	}
	if _, _, err := parseRequest(many); err == nil {
		t.Error("too many OIDs accepted")
	}
	if _, _, err := parseRequest(many[:MaxOIDs]); err != nil {
		t.Errorf("MaxOIDs rejected: %v", err)
	}
	_, _, err = parseRequest([]string{"1.3.6.1", strings.Repeat("9", 500)})
	if !errors.Is(err, errBadOID) || !strings.Contains(err.Error(), "OID 2") || len(err.Error()) > 200 {
		t.Errorf("bad OID error = %v", err)
	}
}
