package ipmi

import (
	"errors"
)

// IPMI message framing (IPMI v2.0 §13.8, the IPMB-style LAN message).
const (
	bmcSlaveAddr   = 0x20 // rsAddr: the BMC
	consoleSWID    = 0x81 // rqAddr: remote console software ID
	maxRequestData = 255  // far above any command this package sends
	minResponseLen = 8    // rqAddr netFn chk1 rsAddr rqSeq cmd cc chk2

	netFnApp  = 0x06
	netFnDCMI = 0x2C // group extension; first data byte is 0xDC

	cmdGetDeviceID         = 0x01
	cmdGetChannelAuthCaps  = 0x38
	cmdSetSessionPrivilege = 0x3B
	cmdCloseSession        = 0x3C
	cmdGetPowerReading     = 0x02
)

// checksum is the IPMB two's-complement checksum: the byte that makes the
// covered bytes plus itself sum to zero modulo 256.
func checksum(b []byte) byte {
	var sum byte
	for _, v := range b {
		sum += v
	}
	return -sum
}

func sumIsZero(b []byte) bool { return checksum(b) == 0 }

// buildRequest frames an IPMI request from the remote console (LUN 0) to the
// BMC. netFn and rqSeq are 6-bit fields; callers validate netFn, rqSeq is
// masked here.
func buildRequest(netFn, cmd, rqSeq byte, data []byte) []byte {
	m := make([]byte, 0, 7+len(data))
	m = append(m, bmcSlaveAddr, netFn<<2)
	m = append(m, checksum(m[0:2]))
	m = append(m, consoleSWID, (rqSeq&0x3F)<<2, cmd)
	m = append(m, data...)
	return append(m, checksum(m[3:]))
}

// response is a parsed IPMI response message.
type response struct {
	rqAddr byte
	netFn  byte
	rqSeq  byte
	cmd    byte
	data   []byte // completion code first; owned copy
}

var errBadMessage = errors.New("malformed IPMI message")

// parseResponse validates the framing and both checksums of an IPMI response
// and copies its data out of the (reused) receive buffer.
func parseResponse(m []byte) (response, error) {
	if len(m) < minResponseLen || !sumIsZero(m[0:3]) || !sumIsZero(m[3:]) {
		return response{}, errBadMessage
	}
	data := make([]byte, len(m)-7)
	copy(data, m[6:len(m)-1])
	return response{rqAddr: m[0], netFn: m[1] >> 2, rqSeq: m[4] >> 2, cmd: m[5], data: data}, nil
}

// answers reports whether r is the response to the request (netFn, cmd, rqSeq).
func (r response) answers(netFn, cmd, rqSeq byte) bool {
	return r.rqAddr == consoleSWID && r.netFn == netFn|1 && r.cmd == cmd && r.rqSeq == rqSeq&0x3F
}
