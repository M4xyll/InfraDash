package ipmi

import (
	"encoding/binary"
	"errors"
)

// RMCP and session framing (IPMI v2.0 §13.6 / §13.27.1).
const (
	rmcpVersion   = 0x06
	rmcpSeqNoAck  = 0xFF // "no RMCP ACK" sequence number
	rmcpClassIPMI = 0x07
	rmcpHeaderLen = 4

	authTypeNone     = 0x00
	authTypeRMCPPlus = 0x06

	payloadIPMI            = 0x00
	payloadOEMExplicit     = 0x02
	payloadOpenSessionReq  = 0x10
	payloadOpenSessionResp = 0x11
	payloadRAKP1           = 0x12
	payloadRAKP2           = 0x13
	payloadRAKP3           = 0x14
	payloadRAKP4           = 0x15
	payloadTypeMask        = 0x3F
	payloadEncrypted       = 0x80
	payloadAuthenticated   = 0x40

	// v2HeaderLen covers auth type, payload type, session ID, session
	// sequence number and payload length (no OEM fields).
	v2HeaderLen    = 12
	nextHeaderIPMI = 0x07
	integrityPad   = 0xFF
)

var errBadPacket = errors.New("malformed RMCP packet")

func appendRMCPHeader(b []byte) []byte {
	return append(b, rmcpVersion, 0x00, rmcpSeqNoAck, rmcpClassIPMI)
}

func validRMCPHeader(p []byte) bool {
	// Bit 7 of the class byte flags an RMCP ACK, which IPMI never uses.
	return len(p) >= rmcpHeaderLen && p[0] == rmcpVersion && p[3] == rmcpClassIPMI
}

// buildV15Packet wraps an IPMI message in an unauthenticated IPMI v1.5
// session header (auth type none, session 0): the only use is the
// pre-session Get Channel Authentication Capabilities request.
func buildV15Packet(msg []byte) []byte {
	p := make([]byte, 0, rmcpHeaderLen+10+len(msg))
	p = appendRMCPHeader(p)
	p = append(p, authTypeNone, 0, 0, 0, 0, 0, 0, 0, 0, byte(len(msg)))
	return append(p, msg...)
}

// parseV15Packet extracts the IPMI message of an IPMI v1.5 datagram.
func parseV15Packet(p []byte) ([]byte, error) {
	if !validRMCPHeader(p) || len(p) < rmcpHeaderLen+10 {
		return nil, errBadPacket
	}
	off := rmcpHeaderLen
	authType := p[off]
	if authType == authTypeRMCPPlus {
		return nil, errBadPacket
	}
	off += 9 // auth type, session sequence number, session ID
	if authType != authTypeNone {
		off += 16 // AuthCode, present for every v1.5 auth type but none
	}
	if len(p) < off+1 {
		return nil, errBadPacket
	}
	n := int(p[off])
	off++
	if len(p) < off+n {
		return nil, errBadPacket
	}
	return p[off : off+n], nil
}

// v2Packet is a parsed RMCP+ datagram. Slices alias the input buffer.
type v2Packet struct {
	payloadType byte // including the encrypted/authenticated bits
	sessionID   uint32
	seq         uint32
	payload     []byte
	signed      []byte // bytes covered by the AuthCode (auth type .. next header)
	authCode    []byte // nil when not authenticated
}

func (p v2Packet) authenticated() bool { return p.payloadType&payloadAuthenticated != 0 }
func (p v2Packet) encrypted() bool     { return p.payloadType&payloadEncrypted != 0 }

// integrityPadLen returns the number of 0xFF bytes so that the AuthCode input
// (session header .. next header) is a multiple of 4 bytes (§13.28.4).
func integrityPadLen(headerAndPayload int) int {
	return (4 - (headerAndPayload+2)%4) % 4
}

// buildV2Packet frames a payload in an RMCP+ session header. When sign is
// non-nil the packet is authenticated: the integrity trailer is appended and
// sign computes the AuthCode over it.
func buildV2Packet(payloadType byte, sessionID, seq uint32, payload []byte, sign func([]byte) []byte) []byte {
	if sign != nil {
		payloadType |= payloadAuthenticated
	}
	p := make([]byte, 0, rmcpHeaderLen+v2HeaderLen+len(payload)+5+32)
	p = appendRMCPHeader(p)
	p = append(p, authTypeRMCPPlus, payloadType)
	p = binary.LittleEndian.AppendUint32(p, sessionID)
	p = binary.LittleEndian.AppendUint32(p, seq)
	p = binary.LittleEndian.AppendUint16(p, uint16(len(payload)))
	p = append(p, payload...)
	if sign == nil {
		return p
	}
	pad := integrityPadLen(len(p) - rmcpHeaderLen)
	for range pad {
		p = append(p, integrityPad)
	}
	p = append(p, byte(pad), nextHeaderIPMI)
	return append(p, sign(p[rmcpHeaderLen:])...)
}

// parseV2Packet splits an RMCP+ datagram. authCodeLen is the AuthCode size
// of the session's integrity algorithm; authenticated packets are refused
// when it is 0 (no session yet). The AuthCode itself is NOT verified here.
func parseV2Packet(p []byte, authCodeLen int) (v2Packet, error) {
	if !validRMCPHeader(p) || len(p) < rmcpHeaderLen+v2HeaderLen {
		return v2Packet{}, errBadPacket
	}
	h := p[rmcpHeaderLen:]
	if h[0] != authTypeRMCPPlus || h[1]&payloadTypeMask == payloadOEMExplicit {
		return v2Packet{}, errBadPacket
	}
	pkt := v2Packet{
		payloadType: h[1],
		sessionID:   binary.LittleEndian.Uint32(h[2:6]),
		seq:         binary.LittleEndian.Uint32(h[6:10]),
	}
	n := int(binary.LittleEndian.Uint16(h[10:12]))
	end := v2HeaderLen + n
	if len(h) < end {
		return v2Packet{}, errBadPacket
	}
	pkt.payload = h[v2HeaderLen:end]
	if !pkt.authenticated() {
		if len(h) != end {
			return v2Packet{}, errBadPacket
		}
		return pkt, nil
	}
	if authCodeLen <= 0 || len(h) < end+2+authCodeLen {
		return v2Packet{}, errBadPacket
	}
	signedEnd := len(h) - authCodeLen
	trailer := h[end:signedEnd] // integrity pad, pad length, next header
	pad := int(trailer[len(trailer)-2])
	// The pad length must account exactly for the bytes between the payload
	// and the AuthCode; pad byte values are covered by the AuthCode anyway.
	if len(trailer) != pad+2 || trailer[len(trailer)-1] != nextHeaderIPMI {
		return v2Packet{}, errBadPacket
	}
	pkt.signed = h[:signedEnd]
	pkt.authCode = h[signedEnd:]
	return pkt, nil
}
