package ipmi

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"encoding/binary"
)

// In-session half of the fake BMC: AuthCode check, AES-CBC-128, commands.

// Fake power reading served by the fake BMC.
const (
	fakePowerCurrent = 245
	fakePowerMin     = 180
	fakePowerMax     = 410
	fakePowerAvg     = 260
	fakePowerTime    = 1765000000
	fakePowerPeriod  = 60000
)

func (b *fakeBMC) sessionMessage(p []byte) [][]byte {
	s := b.sess
	if s == nil || !s.active || binary.LittleEndian.Uint32(p[6:10]) != s.bmcID {
		return nil
	}
	n := int(binary.LittleEndian.Uint16(p[14:16]))
	if len(p) < 16+n+2+s.authLen {
		return nil
	}
	signedEnd := len(p) - s.authLen
	if !hmac.Equal(s.mac(s.k1, p[4:signedEnd])[:s.authLen], p[signedEnd:]) {
		return nil
	}
	padLen := int(p[signedEnd-2])
	if p[signedEnd-1] != 0x07 || signedEnd-2-padLen != 16+n || (signedEnd-4)%4 != 0 {
		return nil
	}
	for _, v := range p[16+n : signedEnd-2] {
		if v != 0xFF {
			return nil
		}
	}
	seq := binary.LittleEndian.Uint32(p[10:14])
	if seq <= s.lastSeq { // replay or reordering: real BMCs drop these
		return nil
	}
	s.lastSeq = seq
	msg := fakeDecrypt(s.aesKey, p[16:16+n])
	if len(msg) < 7 || fakeSum(msg[:3]) != 0 || fakeSum(msg[3:]) != 0 || msg[0] != 0x20 || msg[3] != 0x81 {
		return nil
	}
	req := fakeRequest{seq: seq, netFn: msg[1] >> 2, cmd: msg[5], rqSeq: msg[4] >> 2,
		data: append([]byte(nil), msg[6:len(msg)-1]...)}
	b.requests = append(b.requests, req)
	if int(req.cmd) == b.opts.dropCmd && b.opts.dropCount > 0 {
		b.opts.dropCount--
		return nil
	}
	data := b.execute(req)
	var out [][]byte
	if b.opts.noise {
		stray := append([]byte(nil), msg...)
		stray[4] ^= 0x04 // another rqSeq
		stray[len(stray)-1] = -fakeSum(stray[3 : len(stray)-1])
		out = append(out, []byte("garbage"), b.seal(s, fakeMessage(stray, data), false))
	}
	out = append(out, b.seal(s, fakeMessage(msg, data), int(req.cmd) == b.opts.tamperCmd))
	b.replies++
	if req.netFn == 0x06 && req.cmd == 0x3C {
		b.closes++
		s.active = false
	}
	return out
}

func (b *fakeBMC) execute(req fakeRequest) []byte {
	switch {
	case req.netFn == 0x06 && req.cmd == 0x3B: // Set Session Privilege Level
		if len(req.data) != 1 || req.data[0]&0x0F > b.opts.maxPriv {
			return []byte{0x81}
		}
		return []byte{0x00, req.data[0] & 0x0F}
	case req.netFn == 0x06 && req.cmd == 0x01: // Get Device ID
		return []byte{0x00, 0x20, 0x81, 0x01, 0x23, 0x02, 0xBF, 0x57, 0x01, 0x00, 0x34, 0x12}
	case req.netFn == 0x06 && req.cmd == 0x3C: // Close Session
		if len(req.data) != 4 || binary.LittleEndian.Uint32(req.data) != b.sess.bmcID {
			return []byte{0x87}
		}
		return []byte{0x00}
	case req.netFn == 0x2C && req.cmd == 0x02: // DCMI Get Power Reading
		if string(req.data) != "\xDC\x01\x00\x00" {
			return []byte{0xCC}
		}
		if b.opts.dcmiCC != 0 {
			return []byte{b.opts.dcmiCC}
		}
		r := []byte{0x00, 0xDC}
		for _, v := range []uint16{fakePowerCurrent, fakePowerMin, fakePowerMax, fakePowerAvg} {
			r = binary.LittleEndian.AppendUint16(r, v)
		}
		r = binary.LittleEndian.AppendUint32(r, fakePowerTime)
		r = binary.LittleEndian.AppendUint32(r, fakePowerPeriod)
		return append(r, b.opts.dcmiState)
	}
	return []byte{0xC1}
}

// seal encrypts msg and wraps it in an authenticated RMCP+ packet.
func (b *fakeBMC) seal(s *fakeSession, msg []byte, tamper bool) []byte {
	s.outSeq++
	payload := fakeEncrypt(s.aesKey, msg)
	p := []byte{0x06, 0x00, 0xFF, 0x07, 0x06, 0xC0}
	p = binary.LittleEndian.AppendUint32(p, s.consoleID)
	p = binary.LittleEndian.AppendUint32(p, s.outSeq)
	p = binary.LittleEndian.AppendUint16(p, uint16(len(payload)))
	p = append(p, payload...)
	pad := 0
	for (len(p)-4+pad+2)%4 != 0 {
		pad++
	}
	for range pad {
		p = append(p, 0xFF)
	}
	p = append(p, byte(pad), 0x07)
	code := s.mac(s.k1, p[4:])[:s.authLen]
	if tamper {
		code[0] ^= 0x01
	}
	return append(p, code...)
}

func fakeEncrypt(key, msg []byte) []byte {
	plain := append([]byte(nil), msg...)
	pad := 0
	for (len(plain)+pad+1)%16 != 0 {
		pad++
	}
	for i := 1; i <= pad; i++ {
		plain = append(plain, byte(i))
	}
	plain = append(plain, byte(pad))
	iv := make([]byte, 16)
	_, _ = rand.Read(iv)
	block, _ := aes.NewCipher(key)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, plain)
	return append(iv, out...)
}

func fakeDecrypt(key, payload []byte) []byte {
	if len(payload) < 32 || len(payload)%16 != 0 {
		return nil
	}
	block, _ := aes.NewCipher(key)
	plain := make([]byte, len(payload)-16)
	cipher.NewCBCDecrypter(block, payload[:16]).CryptBlocks(plain, payload[16:])
	pad := int(plain[len(plain)-1])
	if pad >= 16 || pad+1 > len(plain) {
		return nil
	}
	for i := 0; i < pad; i++ {
		if plain[len(plain)-1-pad+i] != byte(i+1) {
			return nil
		}
	}
	return plain[:len(plain)-1-pad]
}
