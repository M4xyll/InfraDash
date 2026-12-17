package ipmi

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

// Known-answer vectors from real sessions between ipmitool 1.8.19 (-vvvvv
// trace) and the fake BMC: every value below was computed by one side and
// verified by the other, so it is what an independent implementation
// expects. ipmitool always uses console session ID 0xA0A2A3A4 and tag 0.

const (
	katUser      = "admin"
	katPassword  = "s3cret-pass"
	katConsoleID = 0xA0A2A3A4
	katBMCID     = 0x0A0B0C0D
	katGUID      = "FAKE-BMC-GUID-01"
	// Request ipmitool sends first in the session: Get HPM.x Capabilities
	// (netFn 0x2C, cmd 0x3E, data 00 02, rqSeq 1), with session sequence 3.
	katRequest = "20 b0 30 81 04 3e 00 02 3b"
	// The fake BMC's encrypted reply to it (cc 0xC1), as ipmitool decrypted it.
	katReply = "81 b4 cb 20 04 3e c1 dd"
)

type katVector struct {
	suite                      *cipherSuite
	rm, rc, rakp2, rakp3       string
	sik, k1, k2, icv           string
	iv, sentPacket, recvPacket string
}

var katVectors = []katVector{{
	suite: &suite17,
	rm:    "6d c3 ad 36 bb 82 80 f0 03 ab 9f 92 14 6f 2f 0c",
	rc:    "2b fe d3 44 73 21 1f 48 ec 8d 3a 4b 2d 4b f4 f3",
	rakp2: "d8 e5 6e 8b 69 b1 8a 07 0c ea ce a7 64 8d 1b 71 e0 48 8c 7d c0 a8 33 13 40 d4 92 ad ce 9d 44 d7",
	rakp3: "92 74 40 20 c8 93 09 46 3b 90 26 ee 0e c8 27 71 47 b5 dc 8b b1 68 e7 87 2c a6 bf 30 85 b7 7c 4a",
	sik:   "06 cb 59 7d d1 a3 3f fc 24 71 91 40 64 21 f9 c0 ea 70 59 7e 37 1f 8c b0 18 f1 1f 45 02 d4 ed 07",
	k1:    "3f a3 c7 29 1b 10 ae 88 99 1b 20 66 a9 aa 0d 9c 49 dd 2d 4d 9e ba 04 71 75 59 c0 35 eb e6 b4 6f",
	k2:    "e8 7d e1 45 3c 29 c1 67 c6 34 cd b1 ed 75 56 e3 e7 95 a9 8f 04 93 c4 98 3a ca dd 39 41 0d 1b ae",
	icv:   "f1 a4 e6 4d fc 1f 7a 25 5f 36 b9 c5 a4 d2 06 2a",
	iv:    "13 44 73 e4 7d c1 d0 e9 77 e7 37 a9 bf ed 22 e5",
	sentPacket: `06 00 ff 07 06 c0 0d 0c 0b 0a 03 00 00 00 20 00
		13 44 73 e4 7d c1 d0 e9 77 e7 37 a9 bf ed 22 e5 78 21 37 ba c6 d2 b4 97 66 57 55 b2 30 f4 ee 69
		ff ff 02 07 08 8b a1 f1 17 0e de 40 88 02 3c cb fe 12 dc ff`,
	recvPacket: `06 00 ff 07 06 c0 a4 a3 a2 a0 01 00 00 00 20 00
		a6 f8 b9 0b dc a0 c5 74 60 aa f0 06 68 03 a5 ac 98 9d fe 08 59 37 0a 7b be 98 5b 1b b6 84 46 0b
		ff ff 02 07 2e c3 4d 74 d8 9d be 47 6a fc 1e a7 7d 81 32 5d`,
}, {
	suite: &suite3,
	rm:    "21 60 33 ba ae 6e f0 80 ed 4a ef a3 dd 8d 90 52",
	rc:    "8b 10 6b b9 be e7 c2 a8 b5 0f dc a2 db 84 26 b0",
	rakp2: "cc a5 f0 7c 34 d6 62 ae 43 98 88 e8 15 c3 e0 78 2a c4 86 21",
	rakp3: "85 ce 04 bf 1b 22 63 0a 6c 80 9e 16 f7 97 85 bf 0f f7 ea 30",
	sik:   "dc 89 35 5c e0 93 66 06 cb 5d a5 67 f4 9d b4 c9 45 bc 2c 67",
	k1:    "33 6b 50 dd d6 49 36 3a ae 9a e4 8b 39 3d da 45 17 e8 62 14",
	k2:    "09 e9 53 00 30 77 33 26 2f 1a 71 b6 d7 65 69 08 83 e4 b6 e4",
	icv:   "f5 8e ef 55 fe 5a 26 40 cf 84 d9 ec",
	iv:    "53 64 60 9c 2e 32 82 03 e1 58 c7 c7 9c 22 b5 40",
	sentPacket: `06 00 ff 07 06 c0 0d 0c 0b 0a 03 00 00 00 20 00
		53 64 60 9c 2e 32 82 03 e1 58 c7 c7 9c 22 b5 40 1e bf c7 90 38 12 b1 93 84 ba 7c 5a fc c7 22 4b
		ff ff 02 07 98 00 69 d2 e9 aa 82 bc 35 d6 75 cb`,
	recvPacket: `06 00 ff 07 06 c0 a4 a3 a2 a0 01 00 00 00 20 00
		fa b1 0a 39 79 99 63 71 77 6b dd c3 c2 bc 5a eb b0 23 ba 5c be 5c b1 31 fa 77 e9 fd 8d ac d9 a2
		ff ff 02 07 56 50 09 c6 0b a3 36 9b fe b2 7f 48`,
}}

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

func assertBytes(t *testing.T, what string, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Errorf("%s:\n got % x\nwant % x", what, got, want)
	}
}

func TestIpmitoolKnownAnswers(t *testing.T) {
	pw := []byte(katPassword)
	for _, v := range katVectors {
		cs := v.suite
		p := rakpParams{consoleID: katConsoleID, bmcID: katBMCID, rm: unhex(t, v.rm), rc: unhex(t, v.rc),
			guid: []byte(katGUID), role: roleByte(privUser), user: katUser}

		assertBytes(t, "RAKP 2 auth code", cs.mac(pw, p.rakp2Input()), unhex(t, v.rakp2))
		assertBytes(t, "RAKP 3 auth code", cs.mac(pw, p.rakp3Input()), unhex(t, v.rakp3))
		keys := cs.deriveKeys(pw, p.sikInput())
		assertBytes(t, "SIK", keys.sik, unhex(t, v.sik))
		assertBytes(t, "K1", keys.k1, unhex(t, v.k1))
		assertBytes(t, "AES key (K2[:16])", keys.aes, unhex(t, v.k2)[:16])
		assertBytes(t, "RAKP 4 ICV", cs.mac(keys.sik, p.rakp4Input())[:cs.icvLen], unhex(t, v.icv))

		// RAKP 1 and RAKP 3 datagrams, byte for byte as ipmitool sent them.
		rakp1 := buildV2Packet(payloadRAKP1, 0, 0, buildRAKP1(0, p.role, katBMCID, p.rm, katUser), nil)
		assertBytes(t, "RAKP 1 packet", rakp1, unhex(t, `06 00 ff 07 06 12 00 00 00 00 00 00 00 00 21 00
			00 00 00 00 0d 0c 0b 0a`+v.rm+`12 00 00 05 61 64 6d 69 6e`))
		rakp3 := buildV2Packet(payloadRAKP3, 0, 0, buildRAKP3(0, katBMCID, unhex(t, v.rakp3)), nil)
		if !bytes.HasSuffix(rakp3, unhex(t, "00 00 00 00 0d 0c 0b 0a"+v.rakp3)) {
			t.Errorf("RAKP 3 packet % x", rakp3)
		}

		// Sealing: same IV ⇒ ipmitool's exact datagram (AES, pads, AuthCode).
		msg := buildRequest(0x2C, 0x3E, 1, []byte{0x00, 0x02})
		assertBytes(t, "IPMI request", msg, unhex(t, katRequest))
		enc, err := encryptAESCBCWithIV(keys.aes, unhex(t, v.iv), msg)
		if err != nil {
			t.Fatal(err)
		}
		sign := func(b []byte) []byte { return cs.authCode(keys.k1, b) }
		assertBytes(t, "sealed request", buildV2Packet(payloadIPMI|payloadEncrypted, katBMCID, 3, enc, sign),
			unhex(t, v.sentPacket))

		// Opening the reply ipmitool accepted.
		s := &Session{suite: cs, consoleID: katConsoleID, bmcID: katBMCID, keys: keys}
		r, seq, ok := s.open(unhex(t, v.recvPacket))
		if !ok || seq != 1 || !r.answers(0x2C, 0x3E, 1) || !bytes.Equal(r.data, []byte{0xC1}) {
			t.Errorf("suite %d: open(reply) = %+v seq %d ok %v", cs.id, r, seq, ok)
		}
	}
}

func TestIpmitoolSetupPackets(t *testing.T) {
	// Get Channel Authentication Capabilities (rqSeq 0, USER).
	caps := buildV15Packet(buildRequest(netFnApp, cmdGetChannelAuthCaps, 0, []byte{0x8E, privUser}))
	assertBytes(t, "auth caps request", caps,
		unhex(t, "06 00 ff 07 00 00 00 00 00 00 00 00 00 09 20 18 c8 81 00 38 8e 02 b7"))
	// Open Session Request, suite 17, max privilege USER.
	open := buildV2Packet(payloadOpenSessionReq, 0, 0, buildOpenSessionRequest(0, privUser, katConsoleID, &suite17), nil)
	assertBytes(t, "open session request", open, unhex(t, `06 00 ff 07 06 10 00 00 00 00 00 00 00 00 20 00
		00 02 00 00 a4 a3 a2 a0 00 00 00 08 03 00 00 00 01 00 00 08 04 00 00 00 02 00 00 08 01 00 00 00`))
}
