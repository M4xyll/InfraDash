package snmp

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeEngine is a minimal authoritative SNMPv3 engine built on this
// package's own encoder. Interop with a real agent is covered by TestNetSNMP;
// this one exists to drive the paths net-snmp does not easily produce.
type fakeEngine struct {
	t        *testing.T
	cfg      Config // the user as configured on the agent
	keys     usmKeys
	engineID []byte
	boots    int64
	time     int64

	discoveryClock  bool   // send the real clock in the discovery report (else 0/0)
	alwaysNotInTime bool   // reject every authenticated request as out of the window
	badMAC          bool   // sign responses with a wrong key
	unauthResponse  bool   // answer authenticated requests without authentication
	dropFirstReq    bool   // lose the first non-discovery request
	reportOID       string // answer requests with this (unauthenticated) report

	mu    sync.Mutex
	reqs  []*message
	seen  int
	plain []*pdu
}

func newFakeEngine(t *testing.T, cfg Config) *fakeEngine {
	e := &fakeEngine{t: t, cfg: cfg, engineID: []byte{0x80, 0x00, 0x1f, 0x88, 0x04, 'p', 'd', 'u'}, boots: 7, time: 12345}
	e.keys = deriveKeys(cfg, e.engineID)
	return e
}

func (e *fakeEngine) handle(req []byte, _ int) [][]byte {
	m, err := decodeMessage(req)
	if err != nil || m.version != wireV3 {
		e.t.Errorf("engine got a bad request: %v", err)
		return nil
	}
	if len(m.usm.engineID) == 0 {
		boots, tm := int64(0), int64(0)
		if e.discoveryClock {
			boots, tm = e.boots, e.time
		}
		return [][]byte{e.report(m.msgID, oidUnknownEngineIDs+".0", false, boots, tm)}
	}
	e.mu.Lock()
	e.seen++
	e.reqs = append(e.reqs, m)
	drop := e.dropFirstReq && e.seen == 1
	e.mu.Unlock()
	if drop {
		return nil
	}
	if e.reportOID != "" {
		return [][]byte{e.report(m.msgID, e.reportOID, false, e.boots, e.time)}
	}
	if m.flags&flagAuth != 0 {
		if string(m.usm.userName) != e.cfg.Username {
			return [][]byte{e.report(m.msgID, oidUnknownUserNames+".0", false, e.boots, e.time)}
		}
		if !verifyMAC(e.cfg.AuthProtocol, e.keys.auth, req, m.authOffset, m.usm.authParams) {
			return [][]byte{e.report(m.msgID, oidWrongDigests+".0", false, e.boots, e.time)}
		}
		if e.alwaysNotInTime || m.usm.boots != e.boots || m.usm.time < e.time-150 || m.usm.time > e.time+150 {
			return [][]byte{e.report(m.msgID, oidNotInTimeWindows+".0", true, e.boots, e.time)}
		}
	}
	p := m.pdu
	if m.flags&flagPriv != 0 {
		pt, _ := aesCFB128(e.keys.priv, privIV(m.usm.boots, m.usm.time, m.usm.privParams), m.encrypted, true)
		sp, err := decodeScopedPDU(pt)
		if err != nil {
			return [][]byte{e.report(m.msgID, oidDecryptionErrors+".0", false, e.boots, e.time)}
		}
		p = sp.pdu
	}
	e.mu.Lock()
	e.plain = append(e.plain, p)
	e.mu.Unlock()
	var vbs []Varbind
	for _, oid := range requestedOIDs(p) {
		vbs = append(vbs, Varbind{OID: oid, Type: Gauge32, Value: uint64(230)})
	}
	return [][]byte{e.response(m, p.requestID, vbs)}
}

func (e *fakeEngine) report(msgID int64, oid string, authed bool, boots, tm int64) []byte {
	pduBytes := encodeTestPDU(e.t, tagReport, 0, 0, 0, []Varbind{{OID: oid, Type: Counter32, Value: uint64(1)}})
	scoped := encodeScopedPDU(e.engineID, nil, pduBytes)
	u := usmParams{engineID: e.engineID, boots: boots, time: tm}
	var flags byte
	if authed {
		flags = flagAuth
		u.userName = []byte(e.cfg.Username)
		u.authParams = make([]byte, e.cfg.AuthProtocol.macLen())
	}
	msg, off := encodeV3(int32(msgID), flags, u, scoped, false)
	if authed {
		sign(e.cfg.AuthProtocol, e.keys.auth, msg, off)
	}
	return msg
}

func (e *fakeEngine) response(req *message, reqID int64, vbs []Varbind) []byte {
	scoped := encodeScopedPDU(e.engineID, nil, encodeTestPDU(e.t, tagResponse, reqID, 0, 0, vbs))
	flags := req.flags &^ flagReportable
	if e.unauthResponse {
		flags = 0
	}
	u := usmParams{engineID: e.engineID, boots: e.boots, time: e.time, userName: []byte(e.cfg.Username)}
	data, encrypted := scoped, false
	if flags&flagPriv != 0 {
		salt := nextSalt()
		u.privParams = salt[:]
		data, _ = aesCFB128(e.keys.priv, privIV(e.boots, e.time, salt[:]), scoped, false)
		encrypted = true
	}
	if flags&flagAuth != 0 {
		u.authParams = make([]byte, e.cfg.AuthProtocol.macLen())
	}
	msg, off := encodeV3(int32(req.msgID), flags, u, data, encrypted)
	if flags&flagAuth != 0 {
		key := e.keys.auth
		if e.badMAC {
			key = []byte("not-the-key")
		}
		sign(e.cfg.AuthProtocol, key, msg, off)
	}
	return msg
}

// requests returns the non-discovery requests seen so far.
func (e *fakeEngine) requests() []*message {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]*message(nil), e.reqs...)
}

func (e *fakeEngine) decrypted() []*pdu {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]*pdu(nil), e.plain...)
}

func (e *fakeEngine) start(t *testing.T) (*fakeAgent, Config) {
	agent := startFakeAgent(t, e.handle)
	cfg := e.cfg
	cfg.Address = agent.addr()
	cfg.Timeout = 300 * time.Millisecond
	return agent, cfg
}

var fakeOIDs = []string{"1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.1", "1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.2"}

func TestGetV3FakeSecurityLevels(t *testing.T) {
	authNoPriv := validV3()
	authNoPriv.AuthProtocol, authNoPriv.PrivProtocol, authNoPriv.PrivPassword = AuthSHA, PrivNone, ""
	shaPriv := validV3()
	shaPriv.AuthProtocol = AuthSHA
	cases := map[string]Config{
		"sha256+aes":   validV3(),
		"sha+aes":      shaPriv,
		"sha":          authNoPriv,
		"noAuthNoPriv": {Version: V3, Username: "public-user"},
	}
	for name, c := range cases {
		for _, clockInDiscovery := range []bool{false, true} {
			e := newFakeEngine(t, c)
			e.discoveryClock = clockInDiscovery
			agent, cfg := e.start(t)
			vbs, err := Get(context.Background(), cfg, fakeOIDs)
			if err != nil {
				t.Fatalf("%s (clock %v): %v", name, clockInDiscovery, err)
			}
			if len(vbs) != 2 || vbs[1].OID != fakeOIDs[1] || vbs[1].Value != uint64(230) {
				t.Errorf("%s: varbinds %+v", name, vbs)
			}
			// Without the clock in discovery an authenticated GET needs one
			// notInTimeWindows round trip first.
			want := 2
			if !clockInDiscovery && c.usesAuth() {
				want = 3
			}
			if n := len(agent.requests()); n != want {
				t.Errorf("%s (clock %v): %d datagrams, want %d", name, clockInDiscovery, n, want)
			}
		}
	}
}

func TestGetV3FakeResyncHappensOnce(t *testing.T) {
	e := newFakeEngine(t, validV3())
	e.alwaysNotInTime = true
	agent, cfg := e.start(t)
	_, err := Get(context.Background(), cfg, fakeOIDs)
	if err == nil || !strings.Contains(err.Error(), "usmStatsNotInTimeWindows") || errors.Is(err, ErrAuthentication) {
		t.Fatalf("err = %v", err)
	}
	if n := len(agent.requests()); n != 3 {
		t.Errorf("%d datagrams, want discovery + 2 attempts", n)
	}
	// The second attempt must carry the clock from the authenticated report.
	if r := e.requests()[1]; r.usm.boots != e.boots || r.usm.time < e.time || r.usm.time > e.time+2 {
		t.Errorf("resynced clock %d/%d, want %d/%d", r.usm.boots, r.usm.time, e.boots, e.time)
	}
}

func TestGetV3FakeAuthenticationFailures(t *testing.T) {
	wrongAuth := validV3()
	wrongAuth.AuthPassword = "another-" + testAuthPass
	wrongUser := validV3()
	wrongUser.Username = "intruder"
	tests := map[string]struct {
		client Config
		report string
		want   string
	}{
		"wrong auth password": {wrongAuth, "", "usmStatsWrongDigests"},
		"unknown user":        {wrongUser, "", "usmStatsUnknownUserNames"},
		"unsupported level":   {validV3(), oidUnsupportedSecLevels + ".0", "usmStatsUnsupportedSecLevels"},
		"decryption error":    {validV3(), oidDecryptionErrors + ".0", "usmStatsDecryptionErrors"},
	}
	for name, tt := range tests {
		e := newFakeEngine(t, validV3())
		e.discoveryClock = true
		e.reportOID = tt.report
		_, cfg := e.start(t)
		cfg.Username, cfg.AuthPassword = tt.client.Username, tt.client.AuthPassword
		_, err := Get(context.Background(), cfg, fakeOIDs)
		if !errors.Is(err, ErrAuthentication) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v", name, err)
			continue
		}
		assertNoSecrets(t, err.Error())
	}
}

func TestGetV3FakeRejectsForgedResponses(t *testing.T) {
	tests := map[string]func(*fakeEngine){
		"bad HMAC":            func(e *fakeEngine) { e.badMAC = true },
		"downgraded response": func(e *fakeEngine) { e.unauthResponse = true },
	}
	for name, mutate := range tests {
		e := newFakeEngine(t, validV3())
		e.discoveryClock = true
		mutate(e)
		_, cfg := e.start(t)
		cfg.Timeout, cfg.Retries = 150*time.Millisecond, -1
		_, err := Get(context.Background(), cfg, fakeOIDs)
		if !errors.Is(err, ErrTimeout) || !strings.Contains(err.Error(), "ignored 1") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestGetV3FakeRetryUsesFreshMsgID(t *testing.T) {
	c := validV3()
	c.PrivProtocol, c.PrivPassword = PrivNone, ""
	e := newFakeEngine(t, c)
	e.discoveryClock = true
	e.dropFirstReq = true
	_, cfg := e.start(t)
	cfg.Timeout = 100 * time.Millisecond
	if _, err := Get(context.Background(), cfg, fakeOIDs); err != nil {
		t.Fatalf("Get: %v", err)
	}
	reqs := e.requests()
	if len(reqs) != 2 {
		t.Fatalf("%d requests", len(reqs))
	}
	if reqs[0].msgID == reqs[1].msgID {
		t.Error("retry reused the msgID")
	}
	if reqs[0].pdu.requestID != reqs[1].pdu.requestID {
		t.Error("retry changed the request-id")
	}
}

func TestGetV3FakeEncryptsScopedPDU(t *testing.T) {
	e := newFakeEngine(t, validV3())
	e.discoveryClock = true
	agent, cfg := e.start(t)
	if _, err := Get(context.Background(), cfg, fakeOIDs); err != nil {
		t.Fatalf("Get: %v", err)
	}
	reqs := agent.requests()
	if strings.Contains(string(reqs[1]), "\x2b\x06\x01\x04\x01\x82\x3e") {
		t.Error("authPriv request carries the OID in clear text")
	}
	if plain := e.decrypted(); len(plain) != 1 || len(plain[0].varbinds) != 2 {
		t.Error("engine could not decrypt the request")
	}
}
