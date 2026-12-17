package ipmi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"net"
	"sync"
	"testing"
)

// fakeBMC is an in-process BMC on a 127.0.0.1 UDP socket. It is written
// directly from the spec with its own byte layouts — it deliberately does
// not reuse the client's builders and parsers — so the client is exercised
// against a second implementation. (It can still share a misreading of the
// spec with the client; see the ipmi_sim integration test and the ipmitool
// cross-check in TestFakeBMCServe.)
type fakeBMC struct {
	opts fakeOptions
	conn *net.UDPConn
	wg   sync.WaitGroup

	mu       sync.Mutex
	sess     *fakeSession
	packets  int           // datagrams received
	requests []fakeRequest // authentic in-session requests, in arrival order
	replies  int           // in-session replies sent
	closes   int           // Close Session commands processed
}

type fakeOptions struct {
	user, password string
	suites         []int // supported cipher suites (default 3 and 17)
	maxPriv        byte  // user privilege limit (default USER)
	dcmiCC         byte  // completion code for Get Power Reading
	dcmiState      byte  // power reading state byte (default 0x40: active)
	silent         bool  // never answer
	tamperCmd      int   // corrupt the AuthCode of replies to this cmd (-1: none)
	dropCmd        int   // ignore the first dropCount requests for this cmd (-1: none)
	dropCount      int
	noise          bool // precede each in-session reply with stray datagrams
}

type fakeRequest struct {
	seq               uint32
	netFn, cmd, rqSeq byte
	data              []byte
}

type fakeSession struct {
	consoleID, bmcID uint32
	suite            int
	newHash          func() hash.Hash
	authLen          int // ICV and session AuthCode length
	rm, rc, guid     []byte
	role             byte
	user             string
	k1, aesKey       []byte
	lastSeq          uint32
	outSeq           uint32
	active           bool
}

func defaultFakeOptions() fakeOptions {
	return fakeOptions{user: "admin", password: "s3cret-pass", maxPriv: privUser,
		dcmiState: 0x40, tamperCmd: -1, dropCmd: -1}
}

func startFakeBMC(t *testing.T, opts fakeOptions) *fakeBMC {
	t.Helper()
	return startFakeBMCOn(t, "127.0.0.1:0", opts)
}

func startFakeBMCOn(t *testing.T, addr string, opts fakeOptions) *fakeBMC {
	t.Helper()
	if opts.suites == nil {
		opts.suites = []int{3, 17}
	}
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.ListenUDP("udp", ua)
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeBMC{opts: opts, conn: conn}
	b.wg.Add(1)
	go b.serve()
	t.Cleanup(func() {
		conn.Close()
		b.wg.Wait()
	})
	return b
}

func (b *fakeBMC) addr() string { return b.conn.LocalAddr().String() }

func (b *fakeBMC) serve() {
	defer b.wg.Done()
	buf := make([]byte, 4096)
	for {
		n, from, err := b.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		b.mu.Lock()
		b.packets++
		var replies [][]byte
		if !b.opts.silent {
			replies = b.handle(append([]byte(nil), buf[:n]...))
		}
		b.mu.Unlock()
		for _, r := range replies {
			_, _ = b.conn.WriteToUDP(r, from)
		}
	}
}

func (b *fakeBMC) handle(p []byte) [][]byte {
	if len(p) < 5 || p[0] != 0x06 || p[3] != 0x07 {
		return nil
	}
	switch p[4] {
	case 0x00:
		return one(b.handleV15(p))
	case 0x06:
		if len(p) < 16 {
			return nil
		}
		n := int(binary.LittleEndian.Uint16(p[14:16]))
		if len(p) < 16+n {
			return nil
		}
		payload := p[16 : 16+n]
		switch p[5] {
		case 0x10:
			return one(b.openSession(payload))
		case 0x12:
			return one(b.rakp1(payload))
		case 0x14:
			return one(b.rakp3(payload))
		case 0xC0:
			return b.sessionMessage(p)
		}
	}
	return nil
}

func one(p []byte) [][]byte {
	if p == nil {
		return nil
	}
	return [][]byte{p}
}

// handleV15 answers Get Channel Authentication Capabilities only.
func (b *fakeBMC) handleV15(p []byte) []byte {
	if len(p) < 14 || p[4] != 0x00 {
		return nil
	}
	n := int(p[13])
	if len(p) < 14+n || n < 7 {
		return nil
	}
	msg := p[14 : 14+n]
	if fakeSum(msg[:3]) != 0 || fakeSum(msg[3:]) != 0 || msg[1]>>2 != 0x06 || msg[5] != 0x38 {
		return nil
	}
	// cc, channel 1, auth types (bit 7: v2.0 data), non-null user names, IPMI v2.0 only, OEM.
	reply := fakeMessage(msg, []byte{0x00, 0x01, 0x80 | 0x04, 0x04, 0x02, 0, 0, 0, 0})
	out := []byte{0x06, 0x00, 0xFF, 0x07, 0x00, 0, 0, 0, 0, 0, 0, 0, 0, byte(len(reply))}
	return append(out, reply...)
}

// fakeMessage builds the IPMI response to request msg (raw request bytes).
func fakeMessage(req []byte, data []byte) []byte {
	netFn := req[1] >> 2
	m := []byte{0x81, (netFn + 1) << 2, 0}
	m[2] = -fakeSum(m[:2])
	m = append(m, 0x20, req[4]&0xFC, req[5])
	m = append(m, data...)
	return append(m, -fakeSum(m[3:]))
}

func fakeSum(b []byte) byte {
	var s byte
	for _, v := range b {
		s += v
	}
	return s
}

func (b *fakeBMC) supports(suite int) bool {
	for _, s := range b.opts.suites {
		if s == suite {
			return true
		}
	}
	return false
}

func fakeSetupPacket(payloadType byte, payload []byte) []byte {
	p := []byte{0x06, 0x00, 0xFF, 0x07, 0x06, payloadType, 0, 0, 0, 0, 0, 0, 0, 0}
	p = binary.LittleEndian.AppendUint16(p, uint16(len(payload)))
	return append(p, payload...)
}

func (b *fakeBMC) openSession(req []byte) []byte {
	if len(req) != 32 {
		return nil
	}
	tag, consoleID := req[0], req[4:8]
	auth, integ, conf := req[12], req[20], req[28]
	suite := 0
	switch {
	case auth == 0x01 && integ == 0x01 && conf == 0x01:
		suite = 3
	case auth == 0x03 && integ == 0x04 && conf == 0x01:
		suite = 17
	}
	if suite == 0 || !b.supports(suite) {
		// 8-byte error form (ipmi_sim sends only tag+status: both are tested).
		reply := append([]byte{tag, 0x11, 0, 0}, consoleID...)
		return fakeSetupPacket(0x11, reply)
	}
	s := &fakeSession{consoleID: binary.LittleEndian.Uint32(consoleID), bmcID: 0x0A0B0C0D, suite: suite,
		newHash: sha1.New, authLen: 12}
	if suite == 17 {
		s.newHash, s.authLen = sha256.New, 16
	}
	b.sess = s
	// Requested privilege 0 means "the highest the proposal allows": answer
	// with the channel limit (ADMIN), as BMCs do (FreeIPMI requests 0).
	maxPriv := req[1] & 0x0F
	if maxPriv == 0 {
		maxPriv = 0x04
	}
	reply := append([]byte{tag, 0x00, maxPriv, 0}, consoleID...)
	reply = binary.LittleEndian.AppendUint32(reply, s.bmcID)
	reply = append(reply, 0, 0, 0, 8, auth, 0, 0, 0, 1, 0, 0, 8, integ, 0, 0, 0, 2, 0, 0, 8, conf, 0, 0, 0)
	return fakeSetupPacket(0x11, reply)
}

func (s *fakeSession) mac(key []byte, parts ...[]byte) []byte {
	m := hmac.New(s.newHash, key)
	for _, p := range parts {
		m.Write(p)
	}
	return m.Sum(nil)
}

func (b *fakeBMC) rakp1(req []byte) []byte {
	s := b.sess
	if s == nil || len(req) < 28 || binary.LittleEndian.Uint32(req[4:8]) != s.bmcID {
		return nil
	}
	ulen := int(req[27])
	if len(req) != 28+ulen {
		return nil
	}
	tag, consoleID := req[0], binary.LittleEndian.AppendUint32(nil, s.consoleID)
	s.rm = append([]byte(nil), req[8:24]...)
	s.role, s.user = req[24], string(req[28:])
	if s.user != b.opts.user {
		return fakeSetupPacket(0x13, append([]byte{tag, 0x0D, 0, 0}, consoleID...))
	}
	s.rc = make([]byte, 16)
	_, _ = rand.Read(s.rc)
	s.guid = []byte("FAKE-BMC-GUID-01")
	code := s.mac([]byte(b.opts.password), consoleID, binary.LittleEndian.AppendUint32(nil, s.bmcID),
		s.rm, s.rc, s.guid, []byte{s.role, byte(ulen)}, []byte(s.user))
	reply := append([]byte{tag, 0x00, 0, 0}, consoleID...)
	reply = append(append(append(reply, s.rc...), s.guid...), code...)
	return fakeSetupPacket(0x13, reply)
}

func (b *fakeBMC) rakp3(req []byte) []byte {
	s := b.sess
	if s == nil || s.rc == nil || len(req) < 8 || binary.LittleEndian.Uint32(req[4:8]) != s.bmcID {
		return nil
	}
	tag, consoleID := req[0], binary.LittleEndian.AppendUint32(nil, s.consoleID)
	pw := []byte(b.opts.password)
	roleName := append([]byte{s.role, byte(len(s.user))}, s.user...)
	want := s.mac(pw, s.rc, consoleID, roleName)
	if !hmac.Equal(want, req[8:]) {
		return fakeSetupPacket(0x15, append([]byte{tag, 0x0F, 0, 0}, consoleID...))
	}
	sik := s.mac(pw, s.rm, s.rc, roleName)
	c1, c2 := make([]byte, 20), make([]byte, 20)
	for i := range c1 {
		c1[i], c2[i] = 1, 2
	}
	s.k1 = s.mac(sik, c1)
	s.aesKey = s.mac(sik, c2)[:16]
	s.active = true
	icv := s.mac(sik, s.rm, binary.LittleEndian.AppendUint32(nil, s.bmcID), s.guid)[:s.authLen]
	return fakeSetupPacket(0x15, append(append([]byte{tag, 0x00, 0, 0}, consoleID...), icv...))
}

func (b *fakeBMC) snapshot() (packets int, requests []fakeRequest, replies, closes int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.packets, append([]fakeRequest(nil), b.requests...), b.replies, b.closes
}
