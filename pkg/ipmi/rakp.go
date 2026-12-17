package ipmi

import (
	"encoding/binary"
)

// Session establishment payloads (IPMI v2.0 §13.17-13.23) and the HMAC
// inputs of the RAKP exchange (§13.31). Session IDs travel little-endian and
// enter every HMAC input exactly as they are sent on the wire.

const (
	privUser = 0x02

	openSessionReqLen  = 32
	openSessionRespLen = 36
	minErrorReplyLen   = 2 // tag, status: all ipmi_sim sends on errors
	consoleIDEnd       = 8 // tag, status, 2 bytes, console session ID
	rakp2FixedLen      = 40
	rakp4FixedLen      = 8
	randomLen          = 16
)

// roleByte is the RAKP 1 "requested maximum privilege" byte: the privilege
// with the name-only lookup bit (0x10), as ipmitool sends by default. The
// whole byte — not only the privilege — enters every RAKP HMAC, so it is
// computed in this one place.
func roleByte(priv byte) byte { return 0x10 | priv }

const (
	algPayloadAuth  = 0x00
	algPayloadInteg = 0x01
	algPayloadConf  = 0x02
)

func appendAlgPayload(b []byte, kind, alg byte) []byte {
	return append(b, kind, 0, 0, 0x08, alg, 0, 0, 0)
}

// parseAlgPayload reads one 8-byte algorithm payload of the expected kind.
func parseAlgPayload(b []byte, kind byte) (byte, bool) {
	if len(b) < 8 || b[0] != kind || b[3] != 0x08 {
		return 0, false
	}
	return b[4] & 0x3F, true
}

func buildOpenSessionRequest(tag, priv byte, consoleID uint32, cs *cipherSuite) []byte {
	b := make([]byte, 0, openSessionReqLen)
	b = append(b, tag, priv, 0, 0)
	b = binary.LittleEndian.AppendUint32(b, consoleID)
	b = appendAlgPayload(b, algPayloadAuth, cs.authAlg)
	b = appendAlgPayload(b, algPayloadInteg, cs.integAlg)
	return appendAlgPayload(b, algPayloadConf, cs.confAlg)
}

type openSessionResponse struct {
	tag, status, maxPriv       byte
	consoleID, bmcID           uint32
	authAlg, integAlg, confAlg byte
}

// errorReply reports whether p is a (possibly truncated) error reply and
// decodes what it carries: replies with a non-zero status may stop right
// after the status byte (ipmi_sim) or after the console session ID.
func errorReply(p []byte) (tag, status byte, consoleID uint32, ok bool) {
	if len(p) < minErrorReplyLen || p[1] == 0 {
		return 0, 0, 0, false
	}
	if len(p) >= consoleIDEnd {
		consoleID = binary.LittleEndian.Uint32(p[4:8])
	}
	return p[0], p[1], consoleID, true
}

// parseOpenSessionResponse also accepts the short error replies.
func parseOpenSessionResponse(p []byte) (openSessionResponse, bool) {
	if tag, status, id, ok := errorReply(p); ok {
		return openSessionResponse{tag: tag, status: status, consoleID: id}, true
	}
	if len(p) < openSessionRespLen {
		return openSessionResponse{}, false
	}
	r := openSessionResponse{tag: p[0], maxPriv: p[2] & 0x0F, consoleID: binary.LittleEndian.Uint32(p[4:8])}
	r.bmcID = binary.LittleEndian.Uint32(p[8:12])
	var ok1, ok2, ok3 bool
	r.authAlg, ok1 = parseAlgPayload(p[12:20], algPayloadAuth)
	r.integAlg, ok2 = parseAlgPayload(p[20:28], algPayloadInteg)
	r.confAlg, ok3 = parseAlgPayload(p[28:36], algPayloadConf)
	return r, ok1 && ok2 && ok3
}

func (r openSessionResponse) matches(cs *cipherSuite) bool {
	return r.authAlg == cs.authAlg && r.integAlg == cs.integAlg && r.confAlg == cs.confAlg
}

func buildRAKP1(tag, role byte, bmcID uint32, rm []byte, user string) []byte {
	b := make([]byte, 0, 28+len(user))
	b = append(b, tag, 0, 0, 0)
	b = binary.LittleEndian.AppendUint32(b, bmcID)
	b = append(b, rm...)
	b = append(b, role, 0, 0, byte(len(user)))
	return append(b, user...)
}

type rakp2 struct {
	tag, status byte
	consoleID   uint32
	rc, guid    []byte
	authCode    []byte
}

// parseRAKP2 copies out of the receive buffer; error replies may be short.
func parseRAKP2(p []byte) (rakp2, bool) {
	if tag, status, id, ok := errorReply(p); ok {
		return rakp2{tag: tag, status: status, consoleID: id}, true
	}
	if len(p) < rakp2FixedLen {
		return rakp2{}, false
	}
	r := rakp2{tag: p[0], consoleID: binary.LittleEndian.Uint32(p[4:8])}
	r.rc = append([]byte(nil), p[8:24]...)
	r.guid = append([]byte(nil), p[24:40]...)
	r.authCode = append([]byte(nil), p[40:]...)
	return r, true
}

func buildRAKP3(tag byte, bmcID uint32, authCode []byte) []byte {
	b := make([]byte, 0, 8+len(authCode))
	b = append(b, tag, 0, 0, 0)
	b = binary.LittleEndian.AppendUint32(b, bmcID)
	return append(b, authCode...)
}

type rakp4 struct {
	tag, status byte
	consoleID   uint32
	icv         []byte
}

func parseRAKP4(p []byte) (rakp4, bool) {
	if tag, status, id, ok := errorReply(p); ok {
		return rakp4{tag: tag, status: status, consoleID: id}, true
	}
	if len(p) < rakp4FixedLen {
		return rakp4{}, false
	}
	return rakp4{tag: p[0], consoleID: binary.LittleEndian.Uint32(p[4:8]),
		icv: append([]byte(nil), p[8:]...)}, true
}

// replyFor reports whether a session-setup reply answers our message: the
// tag must match, and so must the console session ID — except that an error
// reply may omit it (or leave it zero), so it is matched by tag alone.
func replyFor(tag, status byte, consoleID uint32, wantTag byte, wantID uint32) bool {
	if tag != wantTag {
		return false
	}
	return consoleID == wantID || (status != 0 && consoleID == 0)
}

// rakpParams is everything the RAKP HMAC inputs are built from.
type rakpParams struct {
	consoleID, bmcID uint32 // SIDm, SIDc
	rm, rc, guid     []byte // Rm, Rc, GUIDc
	role             byte   // as sent in RAKP 1 (roleByte)
	user             string
}

func le32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

func (r rakpParams) roleAndName() []byte {
	return append([]byte{r.role, byte(len(r.user))}, r.user...)
}

// rakp2Input: SIDm | SIDc | Rm | Rc | GUIDc | role | ULength | UName.
func (r rakpParams) rakp2Input() []byte {
	return concat(le32(r.consoleID), le32(r.bmcID), r.rm, r.rc, r.guid, r.roleAndName())
}

// sikInput: Rm | Rc | role | ULength | UName.
func (r rakpParams) sikInput() []byte {
	return concat(r.rm, r.rc, r.roleAndName())
}

// rakp3Input: Rc | SIDm | role | ULength | UName.
func (r rakpParams) rakp3Input() []byte {
	return concat(r.rc, le32(r.consoleID), r.roleAndName())
}

// rakp4Input: Rm | SIDc | GUIDc.
func (r rakpParams) rakp4Input() []byte {
	return concat(r.rm, le32(r.bmcID), r.guid)
}

func concat(parts ...[]byte) []byte {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]byte, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
