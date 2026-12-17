package ipmi

import (
	"testing"
)

// FuzzParseDatagram feeds arbitrary datagrams to everything that parses
// network input: none of it may panic, and an in-session datagram that was
// not sealed with the session keys must never be accepted.
//
//	go test -run '^$' -fuzz FuzzParseDatagram -fuzztime 30s ./pkg/ipmi/
func FuzzParseDatagram(f *testing.F) {
	for _, v := range katVectors {
		f.Add(unhex(f, v.sentPacket))
		f.Add(unhex(f, v.recvPacket))
	}
	f.Add(unhex(f, "06 00 ff 07 00 00 00 00 00 00 00 00 00 10 81 1c 63 20 00 38 00 01 97 04 03 00 00 00 00 09"))
	f.Add(unhex(f, "06 00 ff 07 06 11 00 00 00 00 00 00 00 00 02 00 07 04"))
	f.Add(unhex(f, `06 00 ff 07 06 11 00 00 00 00 00 00 00 00 24 00 07 00 02 00 44 33 22 11 8c 02 00 00
		00 00 00 08 01 00 00 00 01 00 00 08 01 00 00 00 02 00 00 08 01 00 00 00`))
	f.Add([]byte{})

	v := katVectors[0]
	pw := []byte(katPassword)
	p := rakpParams{consoleID: katConsoleID, bmcID: katBMCID, rm: unhex(f, v.rm), rc: unhex(f, v.rc),
		guid: []byte(katGUID), role: roleByte(privUser), user: katUser}
	keys := v.suite.deriveKeys(pw, p.sikInput())
	genuine := string(unhex(f, v.recvPacket))

	f.Fuzz(func(t *testing.T, data []byte) {
		if msg, err := parseV15Packet(data); err == nil {
			_, _ = parseResponse(msg)
		}
		_, _ = parseResponse(data)
		for _, authLen := range []int{0, 12, 16} {
			_, _ = parseV2Packet(data, authLen)
		}
		for _, pt := range []byte{payloadOpenSessionResp, payloadRAKP2, payloadRAKP4} {
			if payload, ok := preSessionPayload(data, pt); ok {
				_, _ = parseOpenSessionResponse(payload)
				_, _ = parseRAKP2(payload)
				_, _ = parseRAKP4(payload)
			}
		}
		_, _ = parseOpenSessionResponse(data)
		_, _ = parseRAKP2(data)
		_, _ = parseRAKP4(data)
		_, _ = decryptAESCBC(keys.aes, data)
		_, _ = parsePowerReading(data)

		s := &Session{suite: v.suite, consoleID: katConsoleID, bmcID: katBMCID, keys: keys}
		if _, _, ok := s.open(data); ok && string(data) != genuine {
			// Only a datagram carrying a valid AuthCode may pass; finding
			// another would mean forging HMAC-SHA256-128.
			pkt, err := parseV2Packet(data, v.suite.authCdLen)
			if err != nil || !verify(v.suite.authCode(keys.k1, pkt.signed), pkt.authCode) {
				t.Fatalf("accepted a datagram without a valid AuthCode: % X", data)
			}
		}
	})
}
