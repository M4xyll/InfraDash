package snmp

import (
	"bytes"
	"errors"
	"math"
	"testing"
)

func decodeSeeds(t testing.TB) [][]byte {
	oids := [][]uint32{{1, 3, 6, 1, 2, 1, 1, 3, 0}, {1, 3, 6, 1, 4, 1, 318, 1, 1, 26, 9, 4, 3, 1, 7, 1}}
	vbs := []Varbind{
		{OID: "1.3.6.1.2.1.1.3.0", Type: TimeTicks, Value: uint64(42)},
		{OID: "1.3.6.1.2.1.1.1.0", Type: OctetString, Value: []byte("123.4")},
		{OID: "1.3.6.1.2.1.1.2.0", Type: ObjectIdentifier, Value: "1.3.6.1.4.1.318"},
		{OID: "1.3.6.1.2.1.4.20.1.1.1", Type: IPAddress, Value: "192.0.2.1"},
		{OID: "1.3.6.1.2.1.31.1.1.1.6.1", Type: Counter64, Value: uint64(math.MaxUint64)},
		{OID: "1.3.6.1.4.1.1.1", Type: Integer, Value: int64(-1)},
		{OID: "1.3.6.1.4.1.1.2", Type: NoSuchInstance},
	}
	resp := encodeTestPDU(t, tagResponse, 7, 0, 0, vbs)
	report := encodeTestPDU(t, tagReport, 0, 0, 0, []Varbind{{OID: oidNotInTimeWindows + ".0", Type: Counter32, Value: uint64(3)}})
	eid := []byte{0x80, 0, 0x1f, 0x88, 4, 1, 2, 3}
	usm := usmParams{engineID: eid, boots: 1, time: 2, userName: []byte("u"), authParams: make([]byte, 12), privParams: make([]byte, 8)}
	v3plain, _ := encodeV3(1, flagAuth|flagReportable, usm, encodeScopedPDU(eid, nil, resp), false)
	v3enc, _ := encodeV3(2, flagAuth|flagPriv, usm, []byte("ciphertext-bytes"), true)
	v3report, _ := encodeV3(3, 0, usmParams{engineID: eid}, encodeScopedPDU(eid, nil, report), false)
	return [][]byte{
		encodeV2cGet("public", 1, oids),
		encodeTestV2c("public", resp),
		v3plain, v3enc, v3report,
		encodeScopedPDU(eid, []byte("ctx"), resp),
		{0x30, 0x84, 0xff, 0xff, 0xff, 0xff},
		{},
	}
}

// FuzzDecode feeds arbitrary datagrams to the message decoder: it must never
// panic, every error must be a malformed-message error, and whatever it
// accepts must be internally consistent.
func FuzzDecode(f *testing.F) {
	for _, s := range decodeSeeds(f) {
		f.Add(s)
	}
	key := bytes.Repeat([]byte{0x5a}, 32)
	f.Fuzz(func(t *testing.T, data []byte) {
		orig := bytes.Clone(data)
		m, err := decodeMessage(data)
		if !bytes.Equal(orig, data) {
			t.Fatal("decoder modified its input")
		}
		if err != nil {
			if !errors.Is(err, errMalformed) {
				t.Fatalf("error does not wrap errMalformed: %v", err)
			}
			return
		}
		if m.encrypted != nil {
			_, _ = decodeScopedPDU(m.encrypted)
		}
		if m.version == wireV3 {
			verifyMAC(AuthSHA, key, data, m.authOffset, m.usm.authParams)
			verifyMAC(AuthSHA256, key, data, m.authOffset, m.usm.authParams)
		}
		if m.pdu == nil {
			return
		}
		if len(m.pdu.varbinds) > maxDecodedVarbinds {
			t.Fatalf("%d varbinds decoded", len(m.pdu.varbinds))
		}
		for _, vb := range m.pdu.varbinds {
			vb.Number()
			_ = vb.Type.String()
			// Decoded OIDs are canonical: they parse back to themselves.
			arcs, err := parseOID(vb.OID)
			if err != nil || formatOID(arcs) != vb.OID {
				t.Fatalf("decoded OID %q does not round trip: %v", vb.OID, err)
			}
		}
	})
}

// FuzzOID checks that any OID the decoder accepts re-encodes to the exact
// same octets (no ambiguous encodings slip through).
func FuzzOID(f *testing.F) {
	for _, s := range []string{"2b06010201010300", "883703", "908080804f", "00", "2b8001"} {
		f.Add(mustHex(f, s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := decodeOID(data)
		if err != nil {
			return
		}
		arcs, err := parseOID(s)
		if err != nil {
			t.Fatalf("decoded %q does not parse: %v", s, err)
		}
		if enc := appendOIDContent(nil, arcs); !bytes.Equal(enc, data) {
			t.Fatalf("%x decoded to %s which re-encodes to %x", data, s, enc)
		}
	})
}
