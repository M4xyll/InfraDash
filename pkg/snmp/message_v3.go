package snmp

// SNMPv3 message constants (RFC 3412 §6, RFC 3414).
const (
	flagAuth       = 0x01
	flagPriv       = 0x02
	flagReportable = 0x04

	securityModelUSM = 3

	// msgMaxSize we advertise: the largest UDP/IPv4 payload. Our receive
	// buffer (maxDatagram) is larger, so any answer that fits is readable.
	advertisedMaxSize = 65507

	maxInt31       = 1<<31 - 1
	minEngineIDLen = 5  // SnmpEngineID ::= OCTET STRING (SIZE(5..32)), RFC 3411
	maxEngineIDLen = 32 //
)

// usmParams is UsmSecurityParameters (RFC 3414 §2.4).
type usmParams struct {
	engineID   []byte
	boots      int64
	time       int64
	userName   []byte
	authParams []byte
	privParams []byte
}

// scopedPDU is a decoded ScopedPDU (RFC 3412 §6).
type scopedPDU struct {
	contextEngineID []byte
	contextName     []byte
	pdu             *pdu
}

func encodeScopedPDU(contextEngineID, contextName, pduBytes []byte) []byte {
	body := appendTLV(nil, tagOctetString, contextEngineID)
	body = appendTLV(body, tagOctetString, contextName)
	body = append(body, pduBytes...)
	return appendTLV(nil, tagSequence, body)
}

// encodeV3 builds an SNMPv3 message around msgData (an encoded ScopedPDU, or
// its ciphertext when encrypted is true, which then gets wrapped in an OCTET
// STRING). It returns the absolute offset of the msgAuthenticationParameters
// content so the caller can patch the HMAC in place: the MAC is computed over
// the whole message with that field zeroed (RFC 3414 §7.3.1).
func encodeV3(msgID int32, flags byte, u usmParams, msgData []byte, encrypted bool) ([]byte, int) {
	hdr := appendInt(nil, tagInteger, int64(msgID))
	hdr = appendInt(hdr, tagInteger, advertisedMaxSize)
	hdr = appendTLV(hdr, tagOctetString, []byte{flags})
	hdr = appendInt(hdr, tagInteger, securityModelUSM)

	usm := appendTLV(nil, tagOctetString, u.engineID)
	usm = appendInt(usm, tagInteger, u.boots)
	usm = appendInt(usm, tagInteger, u.time)
	usm = appendTLV(usm, tagOctetString, u.userName)
	authOff := len(usm) + headerLen(len(u.authParams))
	usm = appendTLV(usm, tagOctetString, u.authParams)
	usm = appendTLV(usm, tagOctetString, u.privParams)

	usmSeq := appendTLV(nil, tagSequence, usm)
	authOff += headerLen(len(usm))

	body := appendInt(nil, tagInteger, wireV3)
	body = appendTLV(body, tagSequence, hdr)
	authOff += len(body) + headerLen(len(usmSeq))
	body = appendTLV(body, tagOctetString, usmSeq)
	if encrypted {
		body = appendTLV(body, tagOctetString, msgData)
	} else {
		body = append(body, msgData...)
	}
	authOff += headerLen(len(body))
	return appendTLV(nil, tagSequence, body), authOff
}
