package snmp

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Get performs one SNMP GET of up to MaxOIDs OIDs and returns one Varbind per
// requested OID, in the request order. OIDs may have a leading dot; malformed
// OIDs and invalid configurations are rejected before any I/O.
//
// Errors: ErrTimeout (also matching context.DeadlineExceeded when the context
// deadline was the limit), ErrAuthentication for USM failures reported by the
// agent, *ResponseError for a non-zero error-status, the context's error on
// cancellation, or a descriptive error for anything else. Missing objects are
// not errors: their Varbind has Type NoSuchObject or NoSuchInstance.
func Get(ctx context.Context, cfg Config, oids []string) ([]Varbind, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	arcs, canon, err := parseRequest(oids)
	if err != nil {
		return nil, err
	}
	conn, err := cfg.dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("snmp: dial: %w", err)
	}
	if conn == nil {
		return nil, errors.New("snmp: dial returned no connection")
	}
	defer conn.Close()
	// Wake a blocked Read as soon as the context ends, not at the next
	// per-attempt deadline.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	t := &transport{ctx: ctx, conn: conn, cfg: cfg, buf: make([]byte, maxDatagram)}
	if cfg.Version == V2c {
		return t.getV2c(arcs, canon)
	}
	return t.getV3(arcs, canon)
}

// parseRequest validates the requested OIDs and returns their arcs and
// canonical dotted forms (used to check the response and fill Varbind.OID).
func parseRequest(oids []string) ([][]uint32, []string, error) {
	if len(oids) == 0 {
		return nil, nil, errors.New("snmp: no OIDs requested")
	}
	if len(oids) > MaxOIDs {
		return nil, nil, fmt.Errorf("snmp: %d OIDs requested, at most %d per Get", len(oids), MaxOIDs)
	}
	arcs := make([][]uint32, len(oids))
	canon := make([]string, len(oids))
	for i, s := range oids {
		a, err := parseOID(s)
		if err != nil {
			return nil, nil, fmt.Errorf("%w (OID %d: %s)", err, i+1, oidLabel(s))
		}
		arcs[i], canon[i] = a, formatOID(a)
	}
	return arcs, canon, nil
}

func (t *transport) getV2c(arcs [][]uint32, canon []string) ([]Varbind, error) {
	reqID := randomID()
	msg := encodeV2cGet(t.cfg.Community, reqID, arcs)
	var out []Varbind
	err := t.roundTrip(
		func() ([]byte, error) { return msg, nil },
		func(b []byte) (verdict, error) {
			m, err := decodeMessage(b)
			if err != nil {
				return keepWaiting, err
			}
			if m.version != wireV2c || m.pdu.tag != tagResponse {
				return keepWaiting, errUnexpectedMessage
			}
			// The community is deliberately not compared: agents are not
			// required to echo it, and the request-id is the real match.
			if m.pdu.requestID != int64(reqID) {
				return keepWaiting, errStaleResponse
			}
			out, err = checkResponse(m.pdu, canon)
			return finished, err
		})
	if err != nil {
		return nil, err
	}
	return out, nil
}
