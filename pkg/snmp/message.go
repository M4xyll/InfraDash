package snmp

import (
	"fmt"
)

// On-the-wire msgVersion values (RFC 3416 / RFC 3412).
const (
	wireV2c = 1
	wireV3  = 3
)

// message is a decoded SNMP message of either version. Byte slices alias the
// datagram; callers copy whatever they keep beyond handling it.
type message struct {
	version int64

	community []byte // v2c

	// v3 (RFC 3412 §6, RFC 3414 §2.4)
	msgID      int64
	maxSize    int64
	flags      byte
	secModel   int64
	usm        usmParams
	authOffset int        // absolute offset of msgAuthenticationParameters' content
	encrypted  []byte     // msgData when the privacy flag is set
	scoped     *scopedPDU // msgData when in plaintext

	pdu *pdu // the v2c PDU, or scoped.pdu for a plaintext v3 message
}

// encodeV2cGet builds a complete v2c GetRequest message. Retries resend the
// same bytes so a late answer to the first send is still accepted.
func encodeV2cGet(community string, requestID int32, oids [][]uint32) []byte {
	body := appendInt(nil, tagInteger, wireV2c)
	body = appendTLV(body, tagOctetString, []byte(community))
	body = appendGetRequestPDU(body, requestID, oids)
	return appendTLV(nil, tagSequence, body)
}

// decodeMessage parses one datagram. It checks structure only; matching
// request ids and verifying authentication is up to the caller.
func decodeMessage(b []byte) (*message, error) {
	r := newReader(b)
	top, err := r.expect(tagSequence)
	if err != nil {
		return nil, err
	}
	if r.more() {
		return nil, fmt.Errorf("%w: trailing data after message", errMalformed)
	}
	mr := r.sub(top)
	m := &message{authOffset: -1}
	if m.version, err = mr.readInt(); err != nil {
		return nil, err
	}
	switch m.version {
	case wireV2c:
		if m.community, err = mr.readOctets(); err != nil {
			return nil, err
		}
		if m.pdu, err = decodePDU(mr); err != nil {
			return nil, err
		}
	case wireV3:
		if err := decodeV3(mr, m); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: unsupported version %d", errMalformed, m.version)
	}
	if mr.more() {
		return nil, fmt.Errorf("%w: trailing data in message", errMalformed)
	}
	return m, nil
}

func decodeV3(mr *berReader, m *message) error {
	hdrT, err := mr.expect(tagSequence)
	if err != nil {
		return err
	}
	hr := mr.sub(hdrT)
	if m.msgID, err = hr.readInt(); err != nil {
		return err
	}
	if m.maxSize, err = hr.readInt(); err != nil {
		return err
	}
	flags, err := hr.readOctets()
	if err != nil {
		return err
	}
	if len(flags) != 1 {
		return fmt.Errorf("%w: msgFlags of %d octets", errMalformed, len(flags))
	}
	m.flags = flags[0]
	// RFC 3412 §7.2: privacy without authentication is an invalid combination.
	if m.flags&flagPriv != 0 && m.flags&flagAuth == 0 {
		return fmt.Errorf("%w: msgFlags priv without auth", errMalformed)
	}
	if m.secModel, err = hr.readInt(); err != nil {
		return err
	}
	if hr.more() {
		return fmt.Errorf("%w: trailing data in msgGlobalData", errMalformed)
	}
	if m.secModel != securityModelUSM {
		return fmt.Errorf("%w: unsupported security model %d", errMalformed, m.secModel)
	}
	spT, err := mr.expect(tagOctetString)
	if err != nil {
		return err
	}
	if err := decodeUSM(mr.sub(spT), m); err != nil {
		return err
	}
	dataT, err := mr.next()
	if err != nil {
		return err
	}
	if m.flags&flagPriv != 0 {
		if dataT.tag != tagOctetString {
			return fmt.Errorf("%w: encrypted msgData is not an OCTET STRING", errMalformed)
		}
		m.encrypted = mr.content(dataT)
		return nil
	}
	if dataT.tag != tagSequence {
		return fmt.Errorf("%w: plaintext msgData is not a ScopedPDU", errMalformed)
	}
	if m.scoped, err = decodeScopedBody(mr.sub(dataT)); err != nil {
		return err
	}
	m.pdu = m.scoped.pdu
	return nil
}

// decodeUSM parses UsmSecurityParameters (RFC 3414 §2.4) and records where
// msgAuthenticationParameters sits so the HMAC can be checked over the raw
// datagram.
func decodeUSM(sr *berReader, m *message) error {
	seqT, err := sr.expect(tagSequence)
	if err != nil {
		return err
	}
	if sr.more() {
		return fmt.Errorf("%w: trailing data in msgSecurityParameters", errMalformed)
	}
	ur := sr.sub(seqT)
	u := &m.usm
	if u.engineID, err = ur.readOctets(); err != nil {
		return err
	}
	if u.boots, err = ur.readInt(); err != nil {
		return err
	}
	if u.time, err = ur.readInt(); err != nil {
		return err
	}
	if u.userName, err = ur.readOctets(); err != nil {
		return err
	}
	authT, err := ur.expect(tagOctetString)
	if err != nil {
		return err
	}
	u.authParams, m.authOffset = ur.content(authT), authT.start
	if u.privParams, err = ur.readOctets(); err != nil {
		return err
	}
	if ur.more() {
		return fmt.Errorf("%w: trailing data in UsmSecurityParameters", errMalformed)
	}
	if len(u.engineID) > maxEngineIDLen || len(u.userName) > maxUsernameLen {
		return fmt.Errorf("%w: oversized engine ID or user name", errMalformed)
	}
	if u.boots < 0 || u.time < 0 || u.boots > maxInt31 || u.time > maxInt31 {
		return fmt.Errorf("%w: engine boots/time out of range", errMalformed)
	}
	return nil
}

// decodeScopedPDU parses a decrypted ScopedPDU. Trailing octets after it are
// tolerated: block-cipher privacy protocols pad, and the HMAC already covered
// the ciphertext.
func decodeScopedPDU(b []byte) (*scopedPDU, error) {
	r := newReader(b)
	t, err := r.expect(tagSequence)
	if err != nil {
		return nil, err
	}
	return decodeScopedBody(r.sub(t))
}

func decodeScopedBody(sr *berReader) (*scopedPDU, error) {
	var (
		s   scopedPDU
		err error
	)
	if s.contextEngineID, err = sr.readOctets(); err != nil {
		return nil, err
	}
	if s.contextName, err = sr.readOctets(); err != nil {
		return nil, err
	}
	if s.pdu, err = decodePDU(sr); err != nil {
		return nil, err
	}
	if sr.more() {
		return nil, fmt.Errorf("%w: trailing data in ScopedPDU", errMalformed)
	}
	return &s, nil
}
