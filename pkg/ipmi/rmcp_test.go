package ipmi

import (
	"bytes"
	"testing"
)

func TestV15RoundTrip(t *testing.T) {
	msg := buildRequest(netFnApp, cmdGetChannelAuthCaps, 3, []byte{0x8E, 0x02})
	got, err := parseV15Packet(buildV15Packet(msg))
	if err != nil || !bytes.Equal(got, msg) {
		t.Fatalf("got % X, %v", got, err)
	}
	// Real ipmi_sim reply to Get Channel Authentication Capabilities.
	sim := unhex(t, "06 00 ff 07 00 00 00 00 00 00 00 00 00 10 81 1c 63 20 00 38 00 01 97 04 03 00 00 00 00 09")
	msg, err = parseV15Packet(sim)
	if err != nil {
		t.Fatal(err)
	}
	r, err := parseResponse(msg)
	if err != nil || !r.answers(netFnApp, cmdGetChannelAuthCaps, 0) || r.data[2]&0x80 == 0 || r.data[4]&0x02 == 0 {
		t.Fatalf("ipmi_sim auth caps: %+v %v", r, err)
	}
	// With an MD5 auth type the 16-byte AuthCode is skipped.
	md5 := append([]byte{0x06, 0x00, 0xFF, 0x07, 0x02, 0, 0, 0, 0, 0, 0, 0, 0}, make([]byte, 16)...)
	md5 = append(append(md5, byte(len(msg))), msg...)
	if got, err := parseV15Packet(md5); err != nil || !bytes.Equal(got, msg) {
		t.Fatalf("md5 framing: % X, %v", got, err)
	}
}

func TestV15Rejects(t *testing.T) {
	bad := map[string][]byte{
		"empty":        nil,
		"not rmcp":     unhex(t, "07 00 ff 07 00 00 00 00 00 00 00 00 00 01 00"),
		"not ipmi":     unhex(t, "06 00 ff 06 00 00 00 00 00 00 00 00 00 01 00"),
		"rmcp+":        unhex(t, "06 00 ff 07 06 00 00 00 00 00 00 00 00 01 00"),
		"length short": unhex(t, "06 00 ff 07 00 00 00 00 00 00 00 00 00 05 00"),
		"no length":    unhex(t, "06 00 ff 07 00 00 00 00 00 00 00 00 00"),
		"md5 short":    unhex(t, "06 00 ff 07 02 00 00 00 00 00 00 00 00 01 00"),
	}
	for name, p := range bad {
		if _, err := parseV15Packet(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestIntegrityPadLen(t *testing.T) {
	for n := range 64 {
		pad := integrityPadLen(n)
		if pad < 0 || pad > 3 || (n+pad+2)%4 != 0 {
			t.Fatalf("integrityPadLen(%d) = %d", n, pad)
		}
	}
}

func TestV2RoundTrip(t *testing.T) {
	sign := func(b []byte) []byte { return suite3.authCode([]byte("k1"), b) }
	for n := range 40 {
		payload := bytes.Repeat([]byte{0xAB}, n)
		p := buildV2Packet(payloadIPMI|payloadEncrypted, 0x01020304, 7, payload, sign)
		if (len(p)-rmcpHeaderLen-12)%4 != 0 {
			t.Fatalf("n=%d: signed range not DWORD aligned", n)
		}
		pkt, err := parseV2Packet(p, 12)
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		if pkt.payloadType != 0xC0 || pkt.sessionID != 0x01020304 || pkt.seq != 7 ||
			!bytes.Equal(pkt.payload, payload) || !verify(sign(pkt.signed), pkt.authCode) {
			t.Fatalf("n=%d: %+v", n, pkt)
		}
		if _, err := parseV2Packet(p, 16); err == nil {
			t.Fatalf("n=%d: wrong AuthCode length accepted", n)
		}
		if _, err := parseV2Packet(p, 0); err == nil {
			t.Fatalf("n=%d: authenticated packet accepted outside a session", n)
		}
	}
	plain := buildV2Packet(payloadRAKP1, 0, 0, []byte{1, 2, 3}, nil)
	pkt, err := parseV2Packet(plain, 0)
	if err != nil || pkt.authenticated() || pkt.encrypted() || !bytes.Equal(pkt.payload, []byte{1, 2, 3}) {
		t.Fatalf("unauthenticated: %+v %v", pkt, err)
	}
	if _, err := parseV2Packet(append(plain, 0), 0); err == nil {
		t.Fatal("trailing bytes after an unauthenticated payload accepted")
	}
}

func TestV2Rejects(t *testing.T) {
	sign := func(b []byte) []byte { return make([]byte, 12) }
	good := buildV2Packet(payloadIPMI|payloadEncrypted, 1, 1, make([]byte, 32), sign)
	mutate := func(f func(p []byte) []byte) []byte { return f(append([]byte(nil), good...)) }
	bad := map[string][]byte{
		"short":       good[:10],
		"v1.5":        mutate(func(p []byte) []byte { p[4] = 0; return p }),
		"oem payload": mutate(func(p []byte) []byte { p[5] = 0xC2; return p }),
		"length":      mutate(func(p []byte) []byte { p[14] = 0xFF; return p }),
		"next header": mutate(func(p []byte) []byte { p[len(p)-13] = 0x06; return p }),
		"pad length":  mutate(func(p []byte) []byte { p[len(p)-14] = 3; return p }),
		"truncated":   good[:len(good)-1],
	}
	for name, p := range bad {
		if _, err := parseV2Packet(p, 12); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
