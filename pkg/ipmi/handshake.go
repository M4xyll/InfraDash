package ipmi

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Dial establishes an authenticated, integrity-protected and encrypted RMCP+
// session at cfg.Privilege (USER by default): Get Channel Authentication
// Capabilities → Open Session → RAKP 1-4 → Set Session Privilege Level.
func Dial(ctx context.Context, cfg Config) (*Session, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	conn, err := cfg.dialer()(ctx, "udp", cfg.Address)
	if err != nil {
		return nil, fmt.Errorf("ipmi: dial: %w", netError(err))
	}
	s := &Session{t: newTransport(conn, cfg.timeout(), cfg.attempts()), priv: cfg.privilege()}
	if err := s.handshake(ctx, cfg); err != nil {
		if s.active {
			// The session exists on the BMC: free its slot, best effort.
			_ = s.closeSession(ctx)
			s.keys.wipe()
		}
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *Session) handshake(ctx context.Context, cfg Config) error {
	if err := s.channelAuthCaps(ctx); err != nil {
		return err
	}
	suites := cfg.suites()
	var open openSessionResponse
	for i, cs := range suites {
		var err error
		open, err = s.openSession(ctx, cs)
		if err == nil {
			s.suite = cs
			break
		}
		var rej *suiteRejectedError
		if !errors.As(err, &rej) || i == len(suites)-1 {
			return err
		}
	}
	if err := s.rakp(ctx, cfg, open); err != nil {
		return err
	}
	s.active = true
	resp, err := s.command(ctx, netFnApp, cmdSetSessionPrivilege, []byte{s.priv}, s.t.attempts)
	if err != nil {
		return err
	}
	if resp[0] != 0 {
		return &CompletionError{NetFn: netFnApp, Cmd: cmdSetSessionPrivilege, Code: resp[0]}
	}
	return nil
}

// channelAuthCaps checks that the BMC speaks IPMI v2.0 / RMCP+ before any
// credential-bearing exchange.
func (s *Session) channelAuthCaps(ctx context.Context) error {
	s.rqSeq = (s.rqSeq + 1) & 0x3F
	rqSeq := s.rqSeq
	// 0x8E: bit 7 asks for the IPMI v2.0 extended data, channel 0xE is
	// "the channel this request arrives on".
	pkt := buildV15Packet(buildRequest(netFnApp, cmdGetChannelAuthCaps, rqSeq, []byte{0x8E, privUser}))
	var data []byte
	match := func(p []byte) bool {
		msg, err := parseV15Packet(p)
		if err != nil {
			return false
		}
		r, err := parseResponse(msg)
		if err != nil || !r.answers(netFnApp, cmdGetChannelAuthCaps, rqSeq) {
			return false
		}
		data = r.data
		return true
	}
	if err := s.t.exchange(ctx, "get channel authentication capabilities", s.t.attempts, constPacket(pkt), match); err != nil {
		return err
	}
	if data[0] != 0 {
		return fmt.Errorf("ipmi: BMC refused get channel authentication capabilities (IPMI v2.0 unsupported?): %w",
			&CompletionError{NetFn: netFnApp, Cmd: cmdGetChannelAuthCaps, Code: data[0]})
	}
	// data: cc, channel, auth type support (bit 7: v2.0 extended data),
	// status, extended capabilities (bit 1: IPMI v2.0 connections), OEM...
	if len(data) < 5 || data[2]&0x80 == 0 || data[4]&0x02 == 0 {
		return errors.New("ipmi: BMC does not advertise IPMI v2.0 (RMCP+) support")
	}
	return nil
}

// suiteRejectedError marks an Open Session refusal of the proposed
// algorithms, which the auto mode answers by proposing suite 3.
type suiteRejectedError struct{ msg string }

func (e *suiteRejectedError) Error() string { return e.msg }

func (s *Session) openSession(ctx context.Context, cs *cipherSuite) (openSessionResponse, error) {
	consoleID, err := randomSessionID()
	if err != nil {
		return openSessionResponse{}, err
	}
	s.consoleID = consoleID
	tag := s.nextTag()
	pkt := buildV2Packet(payloadOpenSessionReq, 0, 0, buildOpenSessionRequest(tag, s.priv, consoleID, cs), nil)
	var r openSessionResponse
	match := func(p []byte) bool {
		payload, ok := preSessionPayload(p, payloadOpenSessionResp)
		if !ok {
			return false
		}
		resp, ok := parseOpenSessionResponse(payload)
		if !ok || !replyFor(resp.tag, resp.status, resp.consoleID, tag, consoleID) {
			return false
		}
		r = resp
		return true
	}
	if err := s.t.exchange(ctx, "open session", s.t.attempts, constPacket(pkt), match); err != nil {
		return r, err
	}
	if r.status != 0 {
		msg := fmt.Sprintf("ipmi: open session (cipher suite %d): BMC status 0x%02X (%s)", cs.id, r.status, statusText(r.status))
		if suiteRejected(r.status) {
			return r, &suiteRejectedError{msg: msg}
		}
		return r, rakpStatusError(fmt.Sprintf("open session (cipher suite %d)", cs.id), r.status)
	}
	if !r.matches(cs) {
		return r, &suiteRejectedError{msg: fmt.Sprintf(
			"ipmi: open session: BMC answered with other algorithms than cipher suite %d", cs.id)}
	}
	if r.bmcID == 0 {
		return r, errors.New("ipmi: open session: BMC returned a null session ID")
	}
	return r, nil
}

// rakp runs RAKP 1-4: mutual authentication from the password, then derives
// the session keys.
func (s *Session) rakp(ctx context.Context, cfg Config, open openSessionResponse) error {
	cs := s.suite
	s.bmcID = open.bmcID
	params := rakpParams{consoleID: s.consoleID, bmcID: s.bmcID, role: roleByte(s.priv), user: cfg.Username,
		rm: make([]byte, randomLen)}
	if _, err := io.ReadFull(rand.Reader, params.rm); err != nil {
		return errors.New("ipmi: no randomness for RAKP")
	}
	password := []byte(cfg.Password)
	defer wipe(password)

	tag := s.nextTag()
	rakp1 := buildV2Packet(payloadRAKP1, 0, 0, buildRAKP1(tag, params.role, s.bmcID, params.rm, cfg.Username), nil)
	var r2 rakp2
	match2 := func(p []byte) bool {
		payload, ok := preSessionPayload(p, payloadRAKP2)
		if !ok {
			return false
		}
		r, ok := parseRAKP2(payload)
		if !ok || !replyFor(r.tag, r.status, r.consoleID, tag, s.consoleID) {
			return false
		}
		r2 = r
		return true
	}
	if err := s.t.exchange(ctx, "RAKP 1", s.t.attempts, constPacket(rakp1), match2); err != nil {
		return err
	}
	if r2.status != 0 {
		return rakpStatusError("RAKP 2", r2.status)
	}
	params.rc, params.guid = r2.rc, r2.guid
	// The BMC proves it knows the password too: an impostor (or a wrong
	// password on our side) fails here, before we send anything derived
	// from the password.
	if !verify(cs.mac(password, params.rakp2Input()), r2.authCode) {
		return fmt.Errorf("%w: RAKP 2 key exchange authentication code does not verify (wrong password?)", ErrAuthentication)
	}

	keys := cs.deriveKeys(password, params.sikInput())
	tag = s.nextTag()
	rakp3 := buildV2Packet(payloadRAKP3, 0, 0, buildRAKP3(tag, s.bmcID, cs.mac(password, params.rakp3Input())), nil)
	var r4 rakp4
	match4 := func(p []byte) bool {
		payload, ok := preSessionPayload(p, payloadRAKP4)
		if !ok {
			return false
		}
		r, ok := parseRAKP4(payload)
		if !ok || !replyFor(r.tag, r.status, r.consoleID, tag, s.consoleID) {
			return false
		}
		r4 = r
		return true
	}
	if err := s.t.exchange(ctx, "RAKP 3", s.t.attempts, constPacket(rakp3), match4); err != nil {
		keys.wipe()
		return err
	}
	if r4.status != 0 {
		keys.wipe()
		return rakpStatusError("RAKP 4", r4.status)
	}
	if !verify(cs.mac(keys.sik, params.rakp4Input())[:cs.icvLen], r4.icv) {
		keys.wipe()
		return fmt.Errorf("%w: RAKP 4 integrity check value does not verify", ErrAuthentication)
	}
	s.keys = keys
	return nil
}

// preSessionPayload returns the payload of an unauthenticated session-setup
// datagram of the given type (sent outside any session: ID 0).
func preSessionPayload(p []byte, payloadType byte) ([]byte, bool) {
	pkt, err := parseV2Packet(p, 0)
	if err != nil || pkt.payloadType != payloadType || pkt.sessionID != 0 {
		return nil, false
	}
	return pkt.payload, true
}

func constPacket(p []byte) func() ([]byte, error) {
	return func() ([]byte, error) { return p, nil }
}

// nextTag returns a fresh message tag: replies echo it, so a late reply to
// an earlier setup message is never mistaken for the current one.
func (s *Session) nextTag() byte {
	s.tag++
	return s.tag
}

func randomSessionID() (uint32, error) {
	var b [4]byte
	for {
		if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
			return 0, errors.New("ipmi: no randomness for the session ID")
		}
		if id := binary.LittleEndian.Uint32(b[:]); id != 0 {
			return id, nil
		}
	}
}
