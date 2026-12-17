package snmp

import (
	"fmt"
)

// maxDecodedVarbinds caps how many varbinds the decoder materialises from one
// PDU. A GET response carries at most MaxOIDs and a Report one, so anything
// beyond this is garbage that would only cost memory.
const maxDecodedVarbinds = 2 * MaxOIDs

// pdu is a decoded SNMPv2 PDU (RFC 3416 §3).
type pdu struct {
	tag         byte
	requestID   int64
	errorStatus int64
	errorIndex  int64
	varbinds    []Varbind
}

// appendGetRequestPDU encodes a GetRequest-PDU with a NULL value per OID.
func appendGetRequestPDU(dst []byte, requestID int32, oids [][]uint32) []byte {
	var vbs []byte
	var vb, oidContent []byte
	for _, oid := range oids {
		oidContent = appendOIDContent(oidContent[:0], oid)
		vb = appendTLV(vb[:0], tagOID, oidContent)
		vb = append(vb, tagNull, 0)
		vbs = appendTLV(vbs, tagSequence, vb)
	}
	body := appendInt(nil, tagInteger, int64(requestID))
	body = appendInt(body, tagInteger, 0) // error-status
	body = appendInt(body, tagInteger, 0) // error-index
	body = appendTLV(body, tagSequence, vbs)
	return appendTLV(dst, tagGetRequest, body)
}

// decodePDU reads one PDU (any context-specific constructed tag) from r.
func decodePDU(r *berReader) (*pdu, error) {
	t, err := r.next()
	if err != nil {
		return nil, err
	}
	if t.tag&0xe0 != 0xa0 {
		return nil, fmt.Errorf("%w: tag 0x%02x is not a PDU", errMalformed, t.tag)
	}
	pr := r.sub(t)
	p := &pdu{tag: t.tag}
	if p.requestID, err = pr.readInt(); err != nil {
		return nil, err
	}
	if p.errorStatus, err = pr.readInt(); err != nil {
		return nil, err
	}
	if p.errorIndex, err = pr.readInt(); err != nil {
		return nil, err
	}
	vblT, err := pr.expect(tagSequence)
	if err != nil {
		return nil, err
	}
	if pr.more() {
		return nil, fmt.Errorf("%w: trailing data in PDU", errMalformed)
	}
	if p.varbinds, err = decodeVarbinds(pr.sub(vblT)); err != nil {
		return nil, err
	}
	return p, nil
}

func decodeVarbinds(r *berReader) ([]Varbind, error) {
	vbs := []Varbind{}
	for r.more() {
		if len(vbs) == maxDecodedVarbinds {
			return nil, fmt.Errorf("%w: more than %d varbinds", errMalformed, maxDecodedVarbinds)
		}
		vbT, err := r.expect(tagSequence)
		if err != nil {
			return nil, err
		}
		vr := r.sub(vbT)
		oidT, err := vr.expect(tagOID)
		if err != nil {
			return nil, err
		}
		oid, err := decodeOID(vr.content(oidT))
		if err != nil {
			return nil, err
		}
		valT, err := vr.next()
		if err != nil {
			return nil, err
		}
		if vr.more() {
			return nil, fmt.Errorf("%w: trailing data in varbind", errMalformed)
		}
		val, err := decodeValue(valT.tag, vr.content(valT))
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, Varbind{OID: oid, Type: Type(valT.tag), Value: val})
	}
	return vbs, nil
}

// checkResponse maps a Response-PDU to Get's result: a non-zero error-status
// becomes a *ResponseError, otherwise the varbinds must answer exactly the
// requested OIDs in order (RFC 3416 §4.2.1).
func checkResponse(p *pdu, want []string) ([]Varbind, error) {
	if p.errorStatus != 0 {
		return nil, &ResponseError{Status: int(p.errorStatus), Index: int(p.errorIndex)}
	}
	if len(p.varbinds) != len(want) {
		return nil, fmt.Errorf("%w: response has %d varbinds for %d requested OIDs", errMalformed, len(p.varbinds), len(want))
	}
	for i, oid := range want {
		if p.varbinds[i].OID != oid {
			return nil, fmt.Errorf("%w: response varbind %d does not match the requested OID", errMalformed, i+1)
		}
	}
	return p.varbinds, nil
}
