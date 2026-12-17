package snmp

import (
	"bytes"
	"errors"
	"fmt"
	"time"
)

var errBadDigest = errors.New("snmp: response failed HMAC verification")

// engineState is the authoritative engine's identity and clock, learned by
// discovery (and possibly corrected once by a usmStatsNotInTimeWindows report).
type engineState struct {
	engineID []byte
	boots    int64
	time     int64
	learned  time.Time // when time was received, to advance it locally
}

// clock estimates the agent's current boots and time (RFC 3414 §2.3).
func (s *engineState) clock() (boots, engineTime int64) {
	t := s.time + int64(time.Since(s.learned)/time.Second)
	return s.boots, min(t, maxInt31)
}

func (t *transport) getV3(arcs [][]uint32, canon []string) ([]Varbind, error) {
	st, err := t.discover()
	if err != nil {
		return nil, err
	}
	return t.getV3With(st, arcs, canon)
}

// getV3With runs the GET against an already discovered engine.
func (t *transport) getV3With(st *engineState, arcs [][]uint32, canon []string) ([]Varbind, error) {
	keys := deriveKeys(t.cfg, st.engineID)
	defer keys.wipe()

	reqID := randomID()
	scoped := encodeScopedPDU(st.engineID, nil, appendGetRequestPDU(nil, reqID, arcs))
	vbs, err := t.requestV3(st, &keys, reqID, scoped, canon)
	if nt, ok := isNotInTimeWindow(err); ok {
		// RFC 3414 §4: an authenticated report carries the agent's clock;
		// adopt it and try once more.
		st.boots, st.time, st.learned = nt.boots, nt.time, time.Now()
		vbs, err = t.requestV3(st, &keys, reqID, scoped, canon)
	}
	if err != nil {
		return nil, err
	}
	return vbs, nil
}

// discover learns the agent's snmpEngineID, boots and time (RFC 3414 §4): an
// unauthenticated reportable request with an empty user name, answered by a
// usmStatsUnknownEngineIDs report whose USM header carries them.
func (t *transport) discover() (*engineState, error) {
	scoped := encodeScopedPDU(nil, nil, appendGetRequestPDU(nil, randomID(), nil))
	sent := map[int64]bool{}
	var st *engineState
	err := t.roundTrip(
		func() ([]byte, error) {
			id := randomID()
			sent[int64(id)] = true
			msg, _ := encodeV3(id, flagReportable, usmParams{}, scoped, false)
			return msg, nil
		},
		func(b []byte) (verdict, error) {
			m, err := decodeMessage(b)
			if err != nil {
				return keepWaiting, err
			}
			if m.version != wireV3 {
				return keepWaiting, errUnexpectedMessage
			}
			if !sent[m.msgID] {
				return keepWaiting, errStaleResponse
			}
			if m.pdu == nil || m.pdu.tag != tagReport {
				return finished, errors.New("snmp: engine discovery: agent did not answer with a report")
			}
			if n := len(m.usm.engineID); n < minEngineIDLen {
				return finished, fmt.Errorf("snmp: engine discovery: invalid engine ID of %d octets", n)
			}
			st = &engineState{
				engineID: bytes.Clone(m.usm.engineID),
				boots:    m.usm.boots,
				time:     m.usm.time,
				learned:  time.Now(),
			}
			return finished, nil
		})
	if err != nil {
		return nil, fmt.Errorf("%w (during engine discovery)", err)
	}
	return st, nil
}

// requestV3 sends the GET at the configured security level. Each attempt gets
// a fresh msgID (and salt); an answer to any of them is accepted.
func (t *transport) requestV3(st *engineState, keys *usmKeys, reqID int32, scoped []byte, canon []string) ([]Varbind, error) {
	cfg := t.cfg
	flags := byte(flagReportable)
	if cfg.usesAuth() {
		flags |= flagAuth
	}
	if cfg.usesPriv() {
		flags |= flagPriv
	}
	sent := map[int64]bool{}
	build := func() ([]byte, error) {
		id := randomID()
		sent[int64(id)] = true
		boots, now := st.clock()
		u := usmParams{engineID: st.engineID, boots: boots, time: now, userName: []byte(cfg.Username)}
		data, encrypted := scoped, false
		if cfg.usesPriv() {
			salt := nextSalt()
			u.privParams = salt[:]
			ct, err := aesCFB128(keys.priv, privIV(boots, now, salt[:]), scoped, false)
			if err != nil {
				return nil, fmt.Errorf("snmp: encrypt: %w", err)
			}
			data, encrypted = ct, true
		}
		if cfg.usesAuth() {
			u.authParams = make([]byte, cfg.AuthProtocol.macLen())
		}
		msg, off := encodeV3(id, flags, u, data, encrypted)
		if cfg.usesAuth() {
			sign(cfg.AuthProtocol, keys.auth, msg, off)
		}
		return msg, nil
	}

	var out []Varbind
	handle := func(b []byte) (verdict, error) {
		m, err := decodeMessage(b)
		if err != nil {
			return keepWaiting, err
		}
		if m.version != wireV3 {
			return keepWaiting, errUnexpectedMessage
		}
		if !sent[m.msgID] {
			return keepWaiting, errStaleResponse
		}
		p, err := t.openV3(m, b, st, keys)
		if err != nil {
			return keepWaiting, err
		}
		authed := m.flags&flagAuth != 0
		switch p.tag {
		case tagReport:
			return finished, reportResult(p, m, authed)
		case tagResponse:
			// RFC 3412 §7.2: a response travels at the request's
			// security level; anything weaker could be forged.
			if authed != cfg.usesAuth() || (m.flags&flagPriv != 0) != cfg.usesPriv() {
				return keepWaiting, errors.New("snmp: response security level differs from the request")
			}
			if p.requestID != int64(reqID) {
				return keepWaiting, errStaleResponse
			}
			out, err = checkResponse(p, canon)
			return finished, err
		default:
			return keepWaiting, errUnexpectedMessage
		}
	}
	if err := t.roundTrip(build, handle); err != nil {
		return nil, err
	}
	return out, nil
}

// openV3 authenticates then decrypts a received message and returns its PDU.
// Authentication comes first (RFC 3414 §3.2 steps 6-8): nothing from an
// unverified message reaches the decryption or the caller.
func (t *transport) openV3(m *message, raw []byte, st *engineState, keys *usmKeys) (*pdu, error) {
	cfg := t.cfg
	if m.flags&flagAuth != 0 {
		if !cfg.usesAuth() {
			return nil, errors.New("snmp: unexpected authenticated message")
		}
		if !bytes.Equal(m.usm.engineID, st.engineID) || string(m.usm.userName) != cfg.Username {
			return nil, errors.New("snmp: message for another engine or user")
		}
		if !verifyMAC(cfg.AuthProtocol, keys.auth, raw, m.authOffset, m.usm.authParams) {
			return nil, errBadDigest
		}
	}
	if m.flags&flagPriv == 0 {
		return m.pdu, nil
	}
	if !cfg.usesPriv() {
		return nil, errors.New("snmp: unexpected encrypted message")
	}
	if len(m.usm.privParams) != 8 {
		return nil, fmt.Errorf("%w: privacy parameters of %d octets", errMalformed, len(m.usm.privParams))
	}
	plain, err := aesCFB128(keys.priv, privIV(m.usm.boots, m.usm.time, m.usm.privParams), m.encrypted, true)
	if err != nil {
		return nil, fmt.Errorf("snmp: decrypt: %w", err)
	}
	sp, err := decodeScopedPDU(plain)
	if err != nil {
		return nil, fmt.Errorf("%w (after decryption)", err)
	}
	return sp.pdu, nil
}

// reportResult maps a Report-PDU answering our request.
func reportResult(p *pdu, m *message, authed bool) error {
	base, name := reportKind(p)
	if base != oidNotInTimeWindows {
		return reportError(p)
	}
	if !authed {
		// RFC 3414 §3.2 step 7b: only an authenticated message may move our
		// notion of the agent's clock, or anyone could desynchronise us.
		return fmt.Errorf("snmp: agent reported %s in an unauthenticated report", name)
	}
	return &errNotInTimeWindow{boots: m.usm.boots, time: m.usm.time}
}
