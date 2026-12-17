package snmp

import (
	"bytes"
	"context"
	"errors"
	"math"
	"net"
	"strings"
	"testing"
	"time"
)

// v2cResponder answers GetRequests from a table; unknown OIDs get
// NoSuchInstance. The returned closure can be wrapped to misbehave.
func v2cResponder(t *testing.T, table map[string]Varbind) func(req []byte) []byte {
	return func(req []byte) []byte {
		m, err := decodeMessage(req)
		if err != nil || m.version != wireV2c || m.pdu.tag != tagGetRequest {
			t.Errorf("agent got a bad request: %v", err)
			return nil
		}
		if string(m.community) != testCommunity {
			return nil // real agents drop wrong communities silently
		}
		var vbs []Varbind
		for _, oid := range requestedOIDs(m.pdu) {
			vb, ok := table[oid]
			if !ok {
				vb = Varbind{OID: oid, Type: NoSuchInstance}
			}
			vbs = append(vbs, vb)
		}
		return encodeTestV2c(testCommunity, encodeTestPDU(t, tagResponse, m.pdu.requestID, 0, 0, vbs))
	}
}

func v2cConfig(addr string) Config {
	return Config{Address: addr, Version: V2c, Community: testCommunity, Timeout: 200 * time.Millisecond}
}

var pduTable = map[string]Varbind{
	"1.3.6.1.2.1.1.3.0":                   {OID: "1.3.6.1.2.1.1.3.0", Type: TimeTicks, Value: uint64(4242)},
	"1.3.6.1.2.1.1.1.0":                   {OID: "1.3.6.1.2.1.1.1.0", Type: OctetString, Value: []byte("APC Rack PDU")},
	"1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.1":  {OID: "1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.1", Type: Integer, Value: int64(87)},
	"1.3.6.1.4.1.13742.6.5.4.3.1.4.1.1.5": {OID: "1.3.6.1.4.1.13742.6.5.4.3.1.4.1.1.5", Type: Gauge32, Value: uint64(1500)},
	"1.3.6.1.4.1.534.6.6.7.6.5.1.3.0.1":   {OID: "1.3.6.1.4.1.534.6.6.7.6.5.1.3.0.1", Type: OctetString, Value: []byte("123.4")},
	"1.3.6.1.2.1.31.1.1.1.6.1":            {OID: "1.3.6.1.2.1.31.1.1.1.6.1", Type: Counter64, Value: uint64(math.MaxUint64)},
}

func TestGetV2cHappyPath(t *testing.T) {
	respond := v2cResponder(t, pduTable)
	agent := startFakeAgent(t, func(req []byte, _ int) [][]byte { return [][]byte{respond(req)} })
	oids := []string{
		".1.3.6.1.2.1.1.3.0", "1.3.6.1.2.1.1.1.0", "1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.1",
		"1.3.6.1.4.1.13742.6.5.4.3.1.4.1.1.5", "1.3.6.1.4.1.534.6.6.7.6.5.1.3.0.1",
		"1.3.6.1.2.1.31.1.1.1.6.1", "1.3.6.1.2.1.1.3.1",
	}
	vbs, err := Get(context.Background(), v2cConfig(agent.addr()), oids)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(vbs) != len(oids) {
		t.Fatalf("got %d varbinds", len(vbs))
	}
	wantNum := []float64{4242, 0, 87, 1500, 123.4, math.MaxUint64, 0}
	wantOK := []bool{true, false, true, true, true, true, false}
	for i, vb := range vbs {
		if vb.OID != strings.TrimPrefix(oids[i], ".") {
			t.Errorf("varbind %d OID %s", i, vb.OID)
		}
		n, ok := vb.Number()
		if n != wantNum[i] || ok != wantOK[i] {
			t.Errorf("varbind %d (%s): Number() = %v, %v", i, vb.OID, n, ok)
		}
	}
	if string(vbs[1].Value.([]byte)) != "APC Rack PDU" {
		t.Errorf("sysDescr = %q", vbs[1].Value)
	}
	if last := vbs[6]; last.Type != NoSuchInstance || last.Value != nil {
		t.Errorf("missing instance = %+v", last)
	}
	if n := len(agent.requests()); n != 1 {
		t.Errorf("agent saw %d requests", n)
	}
}

func TestGetV2cIgnoresMismatchedRequestID(t *testing.T) {
	respond := v2cResponder(t, pduTable)
	agent := startFakeAgent(t, func(req []byte, _ int) [][]byte {
		m, _ := decodeMessage(req)
		stale := encodeTestV2c(testCommunity, encodeTestPDU(t, tagResponse, m.pdu.requestID+1, 0, 0,
			[]Varbind{{OID: "1.3.6.1.2.1.1.3.0", Type: TimeTicks, Value: uint64(1)}}))
		return [][]byte{stale, []byte("garbage"), respond(req)}
	})
	vbs, err := Get(context.Background(), v2cConfig(agent.addr()), []string{"1.3.6.1.2.1.1.3.0"})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if vbs[0].Value != uint64(4242) {
		t.Errorf("took the stale response: %+v", vbs[0])
	}
}

func TestGetV2cRetryAfterTimeout(t *testing.T) {
	respond := v2cResponder(t, pduTable)
	agent := startFakeAgent(t, func(req []byte, n int) [][]byte {
		if n == 1 {
			return nil // lost
		}
		return [][]byte{respond(req)}
	})
	cfg := v2cConfig(agent.addr())
	cfg.Timeout = 100 * time.Millisecond
	if _, err := Get(context.Background(), cfg, []string{"1.3.6.1.2.1.1.3.0"}); err != nil {
		t.Fatalf("Get: %v", err)
	}
	reqs := agent.requests()
	if len(reqs) != 2 || !bytes.Equal(reqs[0], reqs[1]) {
		t.Errorf("v2c retry must resend the same request; got %d requests", len(reqs))
	}
}

func TestGetV2cTimeout(t *testing.T) {
	for _, tc := range []struct {
		retries, sends int
	}{{-1, 1}, {0, 2}, {2, 3}} {
		agent := startFakeAgent(t, func([]byte, int) [][]byte { return nil })
		cfg := v2cConfig(agent.addr())
		cfg.Timeout, cfg.Retries = 60*time.Millisecond, tc.retries
		start := time.Now()
		_, err := Get(context.Background(), cfg, []string{"1.3.6.1.2.1.1.3.0"})
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("retries %d: err = %v", tc.retries, err)
		}
		assertNoSecrets(t, err.Error())
		if el := time.Since(start); el < time.Duration(tc.sends)*cfg.Timeout {
			t.Errorf("retries %d: returned after %v", tc.retries, el)
		}
		if n := len(agent.requests()); n != tc.sends {
			t.Errorf("retries %d: %d sends, want %d", tc.retries, n, tc.sends)
		}
	}
}

func TestGetV2cWrongCommunityTimesOut(t *testing.T) {
	respond := v2cResponder(t, pduTable)
	agent := startFakeAgent(t, func(req []byte, _ int) [][]byte { return [][]byte{respond(req)} })
	cfg := v2cConfig(agent.addr())
	cfg.Community, cfg.Retries = "wrong-"+testCommunity, -1
	_, err := Get(context.Background(), cfg, []string{"1.3.6.1.2.1.1.3.0"})
	if !errors.Is(err, ErrTimeout) || strings.Contains(err.Error(), cfg.Community) {
		t.Errorf("err = %v", err)
	}
}

func TestGetV2cResponseError(t *testing.T) {
	agent := startFakeAgent(t, func(req []byte, _ int) [][]byte {
		m, _ := decodeMessage(req)
		vbs := []Varbind{{OID: "1.3.6.1.2.1.1.3.0", Type: Null}, {OID: "1.3.6.1.9.9", Type: Null}}
		return [][]byte{encodeTestV2c(testCommunity, encodeTestPDU(t, tagResponse, m.pdu.requestID, 2, 2, vbs))}
	})
	_, err := Get(context.Background(), v2cConfig(agent.addr()), []string{"1.3.6.1.2.1.1.3.0", "1.3.6.1.9.9"})
	var re *ResponseError
	if !errors.As(err, &re) || re.Status != 2 || re.Index != 2 || !strings.Contains(err.Error(), "noSuchName") {
		t.Fatalf("err = %v", err)
	}
}

func TestGetV2cRejectsForeignVarbinds(t *testing.T) {
	agent := startFakeAgent(t, func(req []byte, _ int) [][]byte {
		m, _ := decodeMessage(req)
		vbs := []Varbind{{OID: "1.3.6.1.2.1.1.4.0", Type: Integer, Value: int64(1)}}
		return [][]byte{encodeTestV2c(testCommunity, encodeTestPDU(t, tagResponse, m.pdu.requestID, 0, 0, vbs))}
	})
	_, err := Get(context.Background(), v2cConfig(agent.addr()), []string{"1.3.6.1.2.1.1.3.0"})
	if !errors.Is(err, errMalformed) {
		t.Errorf("err = %v", err)
	}
}

func TestGetContextCancel(t *testing.T) {
	agent := startFakeAgent(t, func([]byte, int) [][]byte { return nil })
	cfg := v2cConfig(agent.addr())
	cfg.Timeout = 10 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := Get(ctx, cfg, []string{"1.3.6.1.2.1.1.3.0"})
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrTimeout) {
		t.Errorf("err = %v", err)
	}
	if el := time.Since(start); el > 2*time.Second {
		t.Errorf("cancel took %v", el)
	}
}

func TestGetContextDeadline(t *testing.T) {
	agent := startFakeAgent(t, func([]byte, int) [][]byte { return nil })
	cfg := v2cConfig(agent.addr())
	cfg.Timeout = 10 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Get(ctx, cfg, []string{"1.3.6.1.2.1.1.3.0"})
	if !errors.Is(err, ErrTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
	if el := time.Since(start); el > 2*time.Second {
		t.Errorf("deadline honoured after %v", el)
	}
}

func TestGetValidatesBeforeIO(t *testing.T) {
	cfg := v2cConfig("127.0.0.1:161")
	cfg.Dial = noDial(t)
	for _, oids := range [][]string{nil, {"1.3.6.x"}, {"1.3.6.1", ""}, make([]string, MaxOIDs+1)} {
		if _, err := Get(context.Background(), cfg, oids); err == nil {
			t.Errorf("%v accepted", oids)
		}
	}
	bad := cfg
	bad.Community = ""
	if _, err := Get(context.Background(), bad, []string{"1.3.6.1"}); !errors.Is(err, errInvalidConfig) {
		t.Errorf("invalid config: %v", err)
	}
}

func TestGetUsesDial(t *testing.T) {
	respond := v2cResponder(t, pduTable)
	agent := startFakeAgent(t, func(req []byte, _ int) [][]byte { return [][]byte{respond(req)} })
	cfg := v2cConfig("pdu.invalid:161")
	var gotNet, gotAddr string
	cfg.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		gotNet, gotAddr = network, address
		return (&net.Dialer{}).DialContext(ctx, "udp", agent.addr())
	}
	if _, err := Get(context.Background(), cfg, []string{"1.3.6.1.2.1.1.3.0"}); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if gotNet != "udp" || gotAddr != "pdu.invalid:161" {
		t.Errorf("Dial(%q, %q)", gotNet, gotAddr)
	}
	denied := errors.New("destination denied by policy")
	cfg.Dial = func(context.Context, string, string) (net.Conn, error) { return nil, denied }
	if _, err := Get(context.Background(), cfg, []string{"1.3.6.1"}); !errors.Is(err, denied) {
		t.Errorf("dial error not wrapped: %v", err)
	}
}
