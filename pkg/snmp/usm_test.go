package snmp

import (
	"bytes"
	"crypto/aes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

var rfcEngineID = []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2}

// RFC 3414 A.3.2: password "maplesyrup", SHA-1.
func TestPasswordToKeySHA1RFC3414(t *testing.T) {
	h := AuthSHA.newHash()
	ku := passwordToKey(h, []byte("maplesyrup"))
	if got := hex.EncodeToString(ku); got != "9fb5cc0381497b3793528939ff788d5d79145211" {
		t.Errorf("Ku = %s", got)
	}
	kul := localizeKey(h, ku, rfcEngineID)
	if got := hex.EncodeToString(kul); got != "6695febc9288e36282235fc7151f128497b38f3f" {
		t.Errorf("Kul = %s", got)
	}
}

// The same derivation with SHA-256 throughout (RFC 7860). Published by
// several independent SNMP stacks for the "maplesyrup" vector; interop is
// additionally checked against net-snmp in TestNetSNMP.
func TestPasswordToKeySHA256(t *testing.T) {
	h := AuthSHA256.newHash()
	kul := localizeKey(h, passwordToKey(h, []byte("maplesyrup")), rfcEngineID)
	if got := hex.EncodeToString(kul); got != "8982e0e549e866db361a6b625d84cccc11162d453ee8ce3a6445c2d6776f0f8b" {
		t.Errorf("Kul = %s", got)
	}
}

func TestPasswordToKeyShortAndLongPasswords(t *testing.T) {
	// Passwords longer than one 64-octet chunk and of lengths that do not
	// divide 64 exercise the sliding window.
	for _, n := range []int{8, 13, 63, 64, 65, 200} {
		pw := bytes.Repeat([]byte("abcdefghijk"), 20)[:n]
		want := naivePasswordToKey(pw)
		if got := passwordToKey(AuthSHA.newHash(), pw); !bytes.Equal(got, want) {
			t.Errorf("len %d: windowed derivation differs from the naive one", n)
		}
	}
}

func naivePasswordToKey(pw []byte) []byte {
	buf := make([]byte, passwordKeyLen)
	for i := range buf {
		buf[i] = pw[i%len(pw)]
	}
	h := AuthSHA.newHash()()
	h.Write(buf)
	return h.Sum(nil)
}

func TestDeriveKeys(t *testing.T) {
	cfg := validV3()
	k := deriveKeys(cfg, rfcEngineID)
	if len(k.auth) != 32 || len(k.priv) != 16 {
		t.Fatalf("key sizes: auth %d priv %d", len(k.auth), len(k.priv))
	}
	h := AuthSHA256.newHash()
	wantPriv := localizeKey(h, passwordToKey(h, []byte(testPrivPass)), rfcEngineID)[:16]
	if !bytes.Equal(k.priv, wantPriv) {
		t.Error("priv key is not the truncated localized key from the auth hash")
	}
	other := deriveKeys(cfg, []byte{0x80, 0, 0, 0, 1})
	if bytes.Equal(k.auth, other.auth) {
		t.Error("keys are not localized to the engine ID")
	}
	k.wipe()
	if !bytes.Equal(k.auth, make([]byte, 32)) || !bytes.Equal(k.priv, make([]byte, 16)) {
		t.Error("wipe left key material")
	}
	if nk := deriveKeys(Config{Version: V3, Username: "u"}, rfcEngineID); nk.auth != nil || nk.priv != nil {
		t.Error("noAuthNoPriv derived keys")
	}
}

// NIST SP 800-38A F.3.13, CFB128-AES128.Encrypt.
func TestAESCFB128NISTVector(t *testing.T) {
	key := mustHex(t, "2b7e151628aed2a6abf7158809cf4f3c")
	var iv [aes.BlockSize]byte
	copy(iv[:], mustHex(t, "000102030405060708090a0b0c0d0e0f"))
	plain := mustHex(t, "6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411e5fbc1191a0a52eff69f2445df4f9b17ad2b417be66c3710")
	want := "3b3fd92eb72dad20333449f8e83cfb4ac8a64537a0b3a93fcde3cdad9f1ce58b26751f67a3cbb140b1808cf187a4f4dfc04b05357c5d1c0eeac4c66f9ff7f2e6"
	ct, err := aesCFB128(key, iv, plain, false)
	if err != nil || hex.EncodeToString(ct) != want {
		t.Fatalf("encrypt = %x, %v", ct, err)
	}
	pt, err := aesCFB128(key, iv, ct, true)
	if err != nil || !bytes.Equal(pt, plain) {
		t.Fatalf("decrypt mismatch: %v", err)
	}
	// Partial last block: CFB is a stream mode, a prefix encrypts to a prefix.
	for _, n := range []int{0, 1, 15, 17, 33} {
		ct, _ := aesCFB128(key, iv, plain[:n], false)
		if hex.EncodeToString(ct) != want[:2*n] {
			t.Errorf("prefix %d: %x", n, ct)
		}
		pt, _ := aesCFB128(key, iv, ct, true)
		if !bytes.Equal(pt, plain[:n]) {
			t.Errorf("prefix %d: decrypt mismatch", n)
		}
	}
}

func TestPrivIV(t *testing.T) {
	iv := privIV(0x01020304, 0x0a0b0c0d, []byte{1, 2, 3, 4, 5, 6, 7, 8})
	if got := hex.EncodeToString(iv[:]); got != "010203040a0b0c0d0102030405060708" {
		t.Errorf("iv = %s", got)
	}
}

func TestSaltAndIDs(t *testing.T) {
	a, b := nextSalt(), nextSalt()
	if a == b {
		t.Error("salt repeated")
	}
	for i := 0; i < 1000; i++ {
		if id := randomID(); id <= 0 {
			t.Fatalf("randomID = %d", id)
		}
	}
}

func TestV3EncodeDecodeAndMAC(t *testing.T) {
	for _, proto := range []AuthProtocol{AuthSHA, AuthSHA256} {
		key := localizeKey(proto.newHash(), passwordToKey(proto.newHash(), []byte(testAuthPass)), rfcEngineID)
		scoped := encodeScopedPDU(rfcEngineID, nil, appendGetRequestPDU(nil, 77, [][]uint32{{1, 3, 6, 1, 2, 1, 1, 3, 0}}))
		u := usmParams{engineID: rfcEngineID, boots: 3, time: 99999, userName: []byte("pdu-reader"), authParams: make([]byte, proto.macLen())}
		msg, off := encodeV3(1234, flagAuth|flagReportable, u, scoped, false)
		if !bytes.Equal(msg[off:off+proto.macLen()], make([]byte, proto.macLen())) {
			t.Fatalf("%s: auth offset does not point at the placeholder", proto)
		}
		sign(proto, key, msg, off)

		m, err := decodeMessage(msg)
		if err != nil {
			t.Fatalf("%s: decode: %v", proto, err)
		}
		if m.version != wireV3 || m.msgID != 1234 || m.flags != flagAuth|flagReportable || m.authOffset != off ||
			m.usm.boots != 3 || m.usm.time != 99999 || string(m.usm.userName) != "pdu-reader" ||
			!bytes.Equal(m.usm.engineID, rfcEngineID) || m.pdu == nil || m.pdu.requestID != 77 ||
			m.pdu.tag != tagGetRequest || len(m.pdu.varbinds) != 1 || m.pdu.varbinds[0].OID != "1.3.6.1.2.1.1.3.0" {
			t.Fatalf("%s: decoded %+v", proto, m)
		}
		if !verifyMAC(proto, key, msg, m.authOffset, m.usm.authParams) {
			t.Errorf("%s: valid MAC rejected", proto)
		}
		tampered := bytes.Clone(msg)
		tampered[len(tampered)-3] ^= 1 // last OID arc: still well-formed
		tm, err := decodeMessage(tampered)
		if err != nil {
			t.Fatal(err)
		}
		if verifyMAC(proto, key, tampered, tm.authOffset, tm.usm.authParams) {
			t.Errorf("%s: tampered message accepted", proto)
		}
		wrongKey := bytes.Clone(key)
		wrongKey[0] ^= 1
		if verifyMAC(proto, wrongKey, msg, m.authOffset, m.usm.authParams) {
			t.Errorf("%s: wrong key accepted", proto)
		}
		if verifyMAC(proto, key, msg, m.authOffset, m.usm.authParams[:4]) {
			t.Errorf("%s: short MAC accepted", proto)
		}
	}
}

func TestV3EncryptedRoundTrip(t *testing.T) {
	key := mustHex(t, "000102030405060708090a0b0c0d0e0f")
	scoped := encodeScopedPDU(rfcEngineID, nil, appendGetRequestPDU(nil, 5, [][]uint32{{1, 3, 6, 1}}))
	salt := nextSalt()
	ct, _ := aesCFB128(key, privIV(1, 2, salt[:]), scoped, false)
	u := usmParams{engineID: rfcEngineID, boots: 1, time: 2, userName: []byte("u"), authParams: make([]byte, 12), privParams: salt[:]}
	msg, _ := encodeV3(9, flagAuth|flagPriv, u, ct, true)
	m, err := decodeMessage(msg)
	if err != nil {
		t.Fatal(err)
	}
	if m.pdu != nil || !bytes.Equal(m.encrypted, ct) {
		t.Fatal("encrypted msgData not surfaced as ciphertext")
	}
	pt, _ := aesCFB128(key, privIV(m.usm.boots, m.usm.time, m.usm.privParams), m.encrypted, true)
	sp, err := decodeScopedPDU(pt)
	if err != nil || sp.pdu.requestID != 5 {
		t.Fatalf("scoped PDU after decryption: %v", err)
	}
}

func TestDecodeV3RejectsPrivWithoutAuth(t *testing.T) {
	u := usmParams{engineID: rfcEngineID, userName: []byte("u")}
	msg, _ := encodeV3(1, flagPriv, u, []byte{1, 2, 3}, true)
	if _, err := decodeMessage(msg); !errors.Is(err, errMalformed) {
		t.Errorf("err = %v", err)
	}
}

func TestReportMapping(t *testing.T) {
	auth := []string{oidUnsupportedSecLevels, oidUnknownUserNames, oidWrongDigests, oidDecryptionErrors}
	for _, base := range auth {
		for _, oid := range []string{base + ".0", base} {
			p := &pdu{tag: tagReport, varbinds: []Varbind{{OID: oid, Type: Counter32, Value: uint64(1)}}}
			err := reportError(p)
			if !errors.Is(err, ErrAuthentication) || !strings.Contains(err.Error(), reportNames[base]) {
				t.Errorf("%s: err = %v", oid, err)
			}
		}
	}
	p := &pdu{tag: tagReport, varbinds: []Varbind{{OID: "1.3.6.1.6.3.11.2.1.3.0"}}}
	if err := reportError(p); errors.Is(err, ErrAuthentication) || !strings.Contains(err.Error(), "snmpUnknownPDUHandlers") {
		t.Errorf("unknown PDU handlers: %v", err)
	}
	if err := reportError(&pdu{tag: tagReport}); err == nil || errors.Is(err, ErrAuthentication) {
		t.Errorf("empty report: %v", err)
	}
	p = &pdu{tag: tagReport, varbinds: []Varbind{{OID: oidNotInTimeWindows + ".0"}}}
	m := &message{usm: usmParams{boots: 4, time: 50}}
	if nt, ok := isNotInTimeWindow(reportResult(p, m, true)); !ok || nt.boots != 4 || nt.time != 50 {
		t.Error("authenticated notInTimeWindows report not turned into a resync")
	}
	if _, ok := isNotInTimeWindow(reportResult(p, m, false)); ok {
		t.Error("unauthenticated notInTimeWindows report accepted for resync")
	}
}

func TestResponseErrorNames(t *testing.T) {
	tests := map[int]string{2: "noSuchName", 1: "tooBig", 5: "genErr", 16: "authorizationError", 99: "unknown"}
	for status, name := range tests {
		e := &ResponseError{Status: status, Index: 3}
		if !strings.Contains(e.Error(), name) || !strings.Contains(e.Error(), "error-index 3") {
			t.Errorf("status %d: %q", status, e.Error())
		}
	}
}
