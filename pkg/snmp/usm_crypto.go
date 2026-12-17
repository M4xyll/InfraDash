package snmp

import (
	"crypto/aes"
	"crypto/hmac"
	"crypto/rand"
	"encoding/binary"
	"sync"
	"sync/atomic"
)

// sign writes the truncated HMAC of msg into msg[off:off+macLen]. The field
// must hold zeros when called (RFC 3414 §7.3.1).
func sign(p AuthProtocol, key, msg []byte, off int) {
	m := hmac.New(p.newHash(), key)
	m.Write(msg)
	copy(msg[off:off+p.macLen()], m.Sum(nil))
}

// verifyMAC checks the msgAuthenticationParameters of a received message: it
// recomputes the HMAC over a copy of raw with that field zeroed and compares
// in constant time (RFC 3414 §7.3.2).
func verifyMAC(p AuthProtocol, key, raw []byte, off int, got []byte) bool {
	n := p.macLen()
	if len(got) != n || off < 0 || off+n > len(raw) {
		return false
	}
	tmp := append([]byte(nil), raw...)
	clear(tmp[off : off+n])
	m := hmac.New(p.newHash(), key)
	m.Write(tmp)
	return hmac.Equal(m.Sum(nil)[:n], got)
}

// privIV builds the AES-CFB IV of RFC 3826 §3.1.2.1: the authoritative
// engine's boots and time, then the 64-bit salt sent in msgPrivacyParameters.
func privIV(boots, engineTime int64, salt []byte) [aes.BlockSize]byte {
	var iv [aes.BlockSize]byte
	binary.BigEndian.PutUint32(iv[0:4], uint32(boots))
	binary.BigEndian.PutUint32(iv[4:8], uint32(engineTime))
	copy(iv[8:], salt)
	return iv
}

// aesCFB128 en/decrypts data with AES-128 in CFB mode with a 128-bit segment
// (usmAesCfb128Protocol). It is written out rather than using crypto/cipher's
// CFB constructors, which are deprecated in favour of AEAD modes we cannot
// use here: the cipher mode is fixed by the RFC.
func aesCFB128(key []byte, iv [aes.BlockSize]byte, data []byte, decrypt bool) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(data))
	fb := iv // feedback register: IV, then the previous ciphertext block
	var ks [aes.BlockSize]byte
	for i := 0; i < len(data); i += aes.BlockSize {
		block.Encrypt(ks[:], fb[:])
		n := min(aes.BlockSize, len(data)-i)
		for j := 0; j < n; j++ {
			out[i+j] = data[i+j] ^ ks[j]
		}
		if decrypt {
			copy(fb[:], data[i:i+n])
		} else {
			copy(fb[:], out[i:i+n])
		}
	}
	return out, nil
}

// The salt must never repeat for a given key and boots/time (RFC 3826
// §3.1.2.1). A process-wide counter seeded randomly guarantees that within
// the process and makes collisions across restarts negligible.
var (
	saltOnce    sync.Once
	saltCounter atomic.Uint64
)

func nextSalt() [8]byte {
	saltOnce.Do(func() {
		var seed [8]byte
		_, _ = rand.Read(seed[:]) // crypto/rand.Read never fails (Go ≥ 1.24)
		saltCounter.Store(binary.BigEndian.Uint64(seed[:]))
	})
	var s [8]byte
	binary.BigEndian.PutUint64(s[:], saltCounter.Add(1))
	return s
}

// randomID returns a random positive 31-bit value for msgID and request-id.
// Unpredictable ids make blind spoofing of responses harder.
func randomID() int32 {
	var b [4]byte
	_, _ = rand.Read(b[:])
	v := int32(binary.BigEndian.Uint32(b[:]) & maxInt31)
	if v == 0 {
		v = 1
	}
	return v
}
