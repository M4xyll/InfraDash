package snmp

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
)

// appendTestVarbind encodes a varbind with a value, as an agent would.
func appendTestVarbind(t testing.TB, dst []byte, vb Varbind) []byte {
	t.Helper()
	arcs, err := parseOID(vb.OID)
	if err != nil {
		t.Fatalf("test OID %q: %v", vb.OID, err)
	}
	body := appendTLV(nil, tagOID, appendOIDContent(nil, arcs))
	tag := byte(vb.Type)
	switch vb.Type {
	case Integer:
		body = appendInt(body, tag, vb.Value.(int64))
	case Counter32, Gauge32, TimeTicks, Counter64:
		body = appendUint(body, tag, vb.Value.(uint64))
	case OctetString, Opaque:
		body = appendTLV(body, tag, vb.Value.([]byte))
	case ObjectIdentifier:
		v, err := parseOID(vb.Value.(string))
		if err != nil {
			t.Fatalf("test OID value: %v", err)
		}
		body = appendTLV(body, tag, appendOIDContent(nil, v))
	case IPAddress:
		a := netip.MustParseAddr(vb.Value.(string)).As4()
		body = appendTLV(body, tag, a[:])
	default:
		body = append(body, tag, 0)
	}
	return appendTLV(dst, tagSequence, body)
}

func encodeTestPDU(t testing.TB, tag byte, reqID, status, index int64, vbs []Varbind) []byte {
	t.Helper()
	var list []byte
	for _, vb := range vbs {
		list = appendTestVarbind(t, list, vb)
	}
	body := appendInt(nil, tagInteger, reqID)
	body = appendInt(body, tagInteger, status)
	body = appendInt(body, tagInteger, index)
	body = appendTLV(body, tagSequence, list)
	return appendTLV(nil, tag, body)
}

func encodeTestV2c(community string, pduBytes []byte) []byte {
	body := appendInt(nil, tagInteger, wireV2c)
	body = appendTLV(body, tagOctetString, []byte(community))
	body = append(body, pduBytes...)
	return appendTLV(nil, tagSequence, body)
}

// requestedOIDs lists the OIDs of a decoded request PDU.
func requestedOIDs(p *pdu) []string {
	out := make([]string, len(p.varbinds))
	for i, vb := range p.varbinds {
		out[i] = vb.OID
	}
	return out
}

// fakeAgent is an in-process UDP agent. handle gets each datagram and its
// 1-based arrival number and returns the datagrams to send back.
type fakeAgent struct {
	conn *net.UDPConn
	mu   sync.Mutex
	reqs [][]byte
}

func startFakeAgent(t *testing.T, handle func(req []byte, n int) [][]byte) *fakeAgent {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	a := &fakeAgent{conn: conn}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, maxDatagram)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			req := bytes.Clone(buf[:n])
			a.mu.Lock()
			a.reqs = append(a.reqs, req)
			count := len(a.reqs)
			a.mu.Unlock()
			for _, resp := range handle(req, count) {
				_, _ = conn.WriteToUDP(resp, from)
			}
		}
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
	})
	return a
}

func (a *fakeAgent) addr() string { return a.conn.LocalAddr().String() }

func (a *fakeAgent) requests() [][]byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([][]byte(nil), a.reqs...)
}

// noDial is a Config.Dial that fails the test: used to prove validation
// happens before any I/O.
func noDial(t *testing.T) func(ctx context.Context, network, address string) (net.Conn, error) {
	return func(context.Context, string, string) (net.Conn, error) {
		t.Error("Dial must not be called")
		return nil, net.ErrClosed
	}
}
