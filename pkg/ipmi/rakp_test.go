package ipmi

import (
	"bytes"
	"testing"
)

func TestOpenSessionRequest(t *testing.T) {
	got := buildOpenSessionRequest(7, privUser, 0x11223344, &suite3)
	want := unhex(t, `07 02 00 00 44 33 22 11
		00 00 00 08 01 00 00 00 01 00 00 08 01 00 00 00 02 00 00 08 01 00 00 00`)
	assertBytes(t, "suite 3 request", got, want)
}

func TestParseOpenSessionResponseFromIPMISim(t *testing.T) {
	// Real ipmi_sim datagrams (OpenIPMI 2.0.37) to the request above, and to
	// the same request proposing suite 17 (which it does not implement).
	ok := unhex(t, `06 00 ff 07 06 11 00 00 00 00 00 00 00 00 24 00
		07 00 02 00 44 33 22 11 8c 02 00 00 00 00 00 08 01 00 00 00 01 00 00 08 01 00 00 00 02 00 00 08 01 00 00 00`)
	payload, found := preSessionPayload(ok, payloadOpenSessionResp)
	if !found {
		t.Fatal("ipmi_sim success reply not recognised")
	}
	r, valid := parseOpenSessionResponse(payload)
	if !valid || r.tag != 7 || r.status != 0 || r.maxPriv != privUser || r.consoleID != 0x11223344 ||
		r.bmcID != 0x28C || !r.matches(&suite3) || r.matches(&suite17) {
		t.Fatalf("parsed %+v", r)
	}

	rejected := unhex(t, "06 00 ff 07 06 11 00 00 00 00 00 00 00 00 02 00 07 04")
	payload, found = preSessionPayload(rejected, payloadOpenSessionResp)
	if !found {
		t.Fatal("ipmi_sim 2-byte error reply not recognised")
	}
	r, valid = parseOpenSessionResponse(payload)
	if !valid || r.tag != 7 || r.status != 0x04 || !suiteRejected(r.status) || !replyFor(r.tag, r.status, r.consoleID, 7, 0x11223344) {
		t.Fatalf("parsed %+v", r)
	}
}

func TestParseOpenSessionResponseRejects(t *testing.T) {
	full := unhex(t, `07 00 02 00 44 33 22 11 8c 02 00 00
		00 00 00 08 01 00 00 00 01 00 00 08 01 00 00 00 02 00 00 08 01 00 00 00`)
	for name, p := range map[string][]byte{
		"empty":         nil,
		"one byte":      {7},
		"success short": full[:20],
		"bad alg kind":  append(append(append([]byte(nil), full[:12]...), 0x01), full[13:]...),
	} {
		if _, ok := parseOpenSessionResponse(p); ok {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReplyFor(t *testing.T) {
	cases := []struct {
		tag, status byte
		id          uint32
		want        bool
	}{
		{1, 0, 0xAA, true},
		{2, 0, 0xAA, false}, // other tag
		{1, 0, 0xBB, false}, // other session
		{1, 0, 0, false},    // success must name our session
		{1, 0x0D, 0, true},  // short error reply
		{1, 0x0D, 0xBB, false},
	}
	for _, c := range cases {
		if got := replyFor(c.tag, c.status, c.id, 1, 0xAA); got != c.want {
			t.Errorf("replyFor(%+v) = %v", c, got)
		}
	}
}

func TestRAKPMessages(t *testing.T) {
	rm := bytes.Repeat([]byte{0x11}, 16)
	got := buildRAKP1(3, roleByte(privUser), 0x0A0B0C0D, rm, "bob")
	want := append(append(unhex(t, "03 00 00 00 0d 0c 0b 0a"), rm...), 0x12, 0, 0, 3, 'b', 'o', 'b')
	assertBytes(t, "RAKP 1", got, want)

	r2 := append(unhex(t, "03 00 00 00 a4 a3 a2 a0"), bytes.Repeat([]byte{0x22}, 32)...)
	r2 = append(r2, bytes.Repeat([]byte{0x33}, 20)...)
	r, ok := parseRAKP2(r2)
	if !ok || r.tag != 3 || r.consoleID != 0xA0A2A3A4 || !bytes.Equal(r.rc, r2[8:24]) ||
		!bytes.Equal(r.guid, r2[24:40]) || len(r.authCode) != 20 {
		t.Fatalf("RAKP 2: %+v", r)
	}
	r2[8] = 0x99 // copies, not aliases
	if r.rc[0] != 0x22 {
		t.Fatal("RAKP 2 aliases the input")
	}
	if _, ok := parseRAKP2(r2[:39]); ok {
		t.Fatal("short RAKP 2 accepted")
	}
	if r, ok := parseRAKP2([]byte{3, 0x0D}); !ok || r.status != 0x0D || !authStatus(r.status) {
		t.Fatalf("RAKP 2 error reply: %+v", r)
	}

	r4, ok := parseRAKP4(unhex(t, "03 00 00 00 a4 a3 a2 a0 01 02 03 04 05 06 07 08 09 0a 0b 0c"))
	if !ok || r4.status != 0 || len(r4.icv) != 12 || r4.consoleID != 0xA0A2A3A4 {
		t.Fatalf("RAKP 4: %+v", r4)
	}
	if _, ok := parseRAKP4([]byte{3, 0, 0}); ok {
		t.Fatal("short RAKP 4 accepted")
	}
	if r4, ok := parseRAKP4([]byte{3, 0x0F, 0, 0, 0xa4, 0xa3, 0xa2, 0xa0}); !ok || r4.status != 0x0F || r4.consoleID != 0xA0A2A3A4 {
		t.Fatalf("RAKP 4 error reply: %+v", r4)
	}
}

func TestRAKPInputs(t *testing.T) {
	p := rakpParams{consoleID: 0x04030201, bmcID: 0x08070605, rm: bytes.Repeat([]byte{0xAA}, 16),
		rc: bytes.Repeat([]byte{0xBB}, 16), guid: bytes.Repeat([]byte{0xCC}, 16), role: 0x12, user: "ab"}
	role := []byte{0x12, 0x02, 'a', 'b'}
	assertBytes(t, "rakp2", p.rakp2Input(), concat([]byte{1, 2, 3, 4, 5, 6, 7, 8}, p.rm, p.rc, p.guid, role))
	assertBytes(t, "sik", p.sikInput(), concat(p.rm, p.rc, role))
	assertBytes(t, "rakp3", p.rakp3Input(), concat(p.rc, []byte{1, 2, 3, 4}, role))
	assertBytes(t, "rakp4", p.rakp4Input(), concat(p.rm, []byte{5, 6, 7, 8}, p.guid))
}
