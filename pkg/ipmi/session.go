package ipmi

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Session is an established RMCP+ session. Its methods are safe for
// concurrent use; requests are serialised (one outstanding request).
type Session struct {
	mu     sync.Mutex
	t      *transport
	suite  *cipherSuite
	closed bool
	active bool // session keys established: Close must send Close Session

	consoleID uint32 // our session ID: the BMC addresses its packets to it
	bmcID     uint32 // the BMC's session ID: we address ours to it
	keys      sessionKeys

	outSeq uint32 // last session sequence number sent
	inSeq  uint32 // highest authentic BMC sequence number accepted
	rqSeq  byte   // last IPMI rqSeq used (6 bits)
	tag    byte   // last session-setup message tag
	priv   byte   // requested privilege level
}

// CipherSuite returns the cipher suite ID negotiated with the BMC (3 or 17).
func (s *Session) CipherSuite() int { return s.suite.id }

// Command sends one IPMI request in the session and returns the response
// data with the completion code as byte 0. A non-zero completion code is not
// an error here: callers inspect it.
func (s *Session) Command(ctx context.Context, netFn, cmd byte, data []byte) ([]byte, error) {
	if netFn > 0x3F || netFn&1 != 0 {
		return nil, errors.New("ipmi: netFn must be an even (request) 6-bit value")
	}
	if len(data) > maxRequestData {
		return nil, fmt.Errorf("ipmi: request data must be at most %d bytes", maxRequestData)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.active {
		return nil, errors.New("ipmi: session is closed")
	}
	return s.command(ctx, netFn, cmd, data, s.t.attempts)
}

// Close sends Close Session, then closes the socket. Safe to call twice; the
// second call is a no-op.
func (s *Session) Close(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	var err error
	if s.active {
		err = s.closeSession(ctx)
		s.active = false
		s.keys.wipe()
	}
	if cerr := s.t.conn.Close(); cerr != nil && err == nil {
		err = fmt.Errorf("ipmi: close socket: %w", netError(cerr))
	}
	return err
}

// closeSession frees the BMC's session slot (BMCs only have a handful).
// One attempt only: if the reply was lost the session is already gone and a
// retransmission could never get an authenticated answer, only wait; a lost
// request leaves the session to the BMC's inactivity timeout.
func (s *Session) closeSession(ctx context.Context) error {
	resp, err := s.command(ctx, netFnApp, cmdCloseSession, le32(s.bmcID), 1)
	if err != nil {
		return err
	}
	if resp[0] != 0 {
		return &CompletionError{NetFn: netFnApp, Cmd: cmdCloseSession, Code: resp[0]}
	}
	return nil
}

// command runs one request/response exchange. Caller holds s.mu.
func (s *Session) command(ctx context.Context, netFn, cmd byte, data []byte, attempts int) ([]byte, error) {
	s.rqSeq = (s.rqSeq + 1) & 0x3F
	rqSeq := s.rqSeq
	msg := buildRequest(netFn, cmd, rqSeq, data)
	var out []byte
	build := func() ([]byte, error) { return s.seal(msg) }
	match := func(p []byte) bool {
		r, seq, ok := s.open(p)
		if !ok || !r.answers(netFn, cmd, rqSeq) {
			return false
		}
		s.inSeq = seq
		out = r.data
		return true
	}
	step := fmt.Sprintf("netFn 0x%02X cmd 0x%02X", netFn, cmd)
	if err := s.t.exchange(ctx, step, attempts, build, match); err != nil {
		return nil, err
	}
	return out, nil
}

// seal encrypts and authenticates an IPMI message with the next session
// sequence number.
func (s *Session) seal(msg []byte) ([]byte, error) {
	if s.outSeq == ^uint32(0) {
		// The spec forbids wrapping to 0; a session never lives that long.
		return nil, errors.New("ipmi: session sequence number exhausted")
	}
	s.outSeq++
	enc, err := encryptAESCBC(s.keys.aes, msg)
	if err != nil {
		return nil, err
	}
	sign := func(b []byte) []byte { return s.suite.authCode(s.keys.k1, b) }
	return buildV2Packet(payloadIPMI|payloadEncrypted, s.bmcID, s.outSeq, enc, sign), nil
}

// open accepts only an encrypted and authenticated IPMI payload addressed to
// this session, with a valid AuthCode, a fresh sequence number, a well-formed
// confidentiality trailer and valid message checksums.
func (s *Session) open(p []byte) (response, uint32, bool) {
	pkt, err := parseV2Packet(p, s.suite.authCdLen)
	if err != nil || pkt.payloadType != payloadIPMI|payloadEncrypted|payloadAuthenticated ||
		pkt.sessionID != s.consoleID {
		return response{}, 0, false
	}
	if !verify(s.suite.authCode(s.keys.k1, pkt.signed), pkt.authCode) {
		return response{}, 0, false
	}
	// Replay protection: BMC sequence numbers only increase. 0 is tolerated
	// for BMCs that never number their packets.
	if pkt.seq != 0 && pkt.seq <= s.inSeq {
		return response{}, 0, false
	}
	plain, err := decryptAESCBC(s.keys.aes, pkt.payload)
	if err != nil {
		return response{}, 0, false
	}
	r, err := parseResponse(plain)
	if err != nil {
		return response{}, 0, false
	}
	if pkt.seq == 0 {
		return r, s.inSeq, true
	}
	return r, pkt.seq, true
}
