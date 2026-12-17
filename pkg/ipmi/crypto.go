package ipmi

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"hash"
	"io"
)

// Algorithm numbers of the Open Session algorithm payloads (§13.28).
const (
	authRAKPHMACSHA1   = 0x01
	authRAKPHMACSHA256 = 0x03
	integHMACSHA196    = 0x01
	integHMACSHA256128 = 0x04
	confAESCBC128      = 0x01

	aesKeyLen = 16
	aesBlock  = aes.BlockSize
)

// cipherSuite binds the three algorithms of a standard cipher suite ID.
type cipherSuite struct {
	id        int
	authAlg   byte
	integAlg  byte
	confAlg   byte
	hash      func() hash.Hash
	macLen    int // full HMAC size: RAKP 2/3 auth codes, SIK, K1, K2
	icvLen    int // RAKP 4 integrity check value (HMAC-SHA1-96 / HMAC-SHA256-128)
	authCdLen int // session AuthCode (same truncation as the ICV for suites 3/17)
}

var (
	suite3 = cipherSuite{
		id: 3, authAlg: authRAKPHMACSHA1, integAlg: integHMACSHA196, confAlg: confAESCBC128,
		hash: sha1.New, macLen: sha1.Size, icvLen: 12, authCdLen: 12,
	}
	suite17 = cipherSuite{
		id: 17, authAlg: authRAKPHMACSHA256, integAlg: integHMACSHA256128, confAlg: confAESCBC128,
		hash: sha256.New, macLen: sha256.Size, icvLen: 16, authCdLen: 16,
	}
)

// mac is the suite's HMAC over the concatenation of parts.
func (cs *cipherSuite) mac(key []byte, parts ...[]byte) []byte {
	m := hmac.New(cs.hash, key)
	for _, p := range parts {
		m.Write(p)
	}
	return m.Sum(nil)
}

// keyConstLen is the length of the K1/K2 derivation constants. The spec
// defines them as 20 bytes; ipmitool and FreeIPMI keep 20 bytes for the
// SHA-256 suites too (only the HMAC changes), so this is what BMCs expect.
const keyConstLen = 20

// sessionKeys is the keying material of an established session (§13.31/13.32).
type sessionKeys struct {
	sik []byte // session integrity key
	k1  []byte // integrity (AuthCode) key
	aes []byte // first 16 bytes of K2
}

// deriveKeys computes SIK = HMAC_Kg(Rm|Rc|role|ULength|UName) with Kg the
// user password (no BMC key support), then K1/K2 = HMAC_SIK(const).
func (cs *cipherSuite) deriveKeys(password []byte, sikInput []byte) sessionKeys {
	sik := cs.mac(password, sikInput)
	c1 := make([]byte, keyConstLen)
	c2 := make([]byte, keyConstLen)
	for i := range c1 {
		c1[i], c2[i] = 0x01, 0x02
	}
	k2 := cs.mac(sik, c2)
	k := sessionKeys{sik: sik, k1: cs.mac(sik, c1), aes: append([]byte(nil), k2[:aesKeyLen]...)}
	wipe(k2)
	return k
}

// wipe zeroes key material that is no longer needed. Go gives no guarantee
// that no copy survives, but this keeps keys out of later heap dumps.
func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func (k *sessionKeys) wipe() {
	wipe(k.sik)
	wipe(k.k1)
	wipe(k.aes)
}

// authCode is the session AuthCode: HMAC_K1 truncated to the suite's length.
func (cs *cipherSuite) authCode(k1, signed []byte) []byte {
	return cs.mac(k1, signed)[:cs.authCdLen]
}

// verify compares a received MAC with the expected one in constant time.
func verify(expected, received []byte) bool {
	return len(expected) == len(received) && hmac.Equal(expected, received)
}

var errBadCiphertext = errors.New("malformed encrypted payload")

// confidentialityPadLen returns the number of pad bytes (0..15) so that
// payload, pad and the pad-length byte fill whole AES blocks (§13.29).
func confidentialityPadLen(n int) int {
	return (aesBlock - (n+1)%aesBlock) % aesBlock
}

// encryptAESCBC returns IV || AES-CBC-128(payload | pad 01 02 .. | padLen),
// the AES-CBC-128 encrypted payload format, with a fresh random IV.
func encryptAESCBC(key, payload []byte) ([]byte, error) {
	iv := make([]byte, aesBlock)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return nil, errors.New("ipmi: no randomness for the IV")
	}
	return encryptAESCBCWithIV(key, iv, payload)
}

func encryptAESCBCWithIV(key, iv, payload []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil || len(iv) != aesBlock {
		return nil, errors.New("ipmi: invalid AES key or IV")
	}
	pad := confidentialityPadLen(len(payload))
	out := make([]byte, aesBlock, aesBlock+len(payload)+pad+1)
	copy(out, iv)
	out = append(out, payload...)
	for i := 1; i <= pad; i++ {
		out = append(out, byte(i))
	}
	out = append(out, byte(pad))
	body := out[aesBlock:]
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(body, body)
	return out, nil
}

// decryptAESCBC reverses encryptAESCBC and checks the confidentiality
// trailer. It must only see payloads whose AuthCode already verified.
func decryptAESCBC(key, enc []byte) ([]byte, error) {
	if len(enc) < 2*aesBlock || len(enc)%aesBlock != 0 {
		return nil, errBadCiphertext
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errBadCiphertext
	}
	plain := make([]byte, len(enc)-aesBlock)
	cipher.NewCBCDecrypter(block, enc[:aesBlock]).CryptBlocks(plain, enc[aesBlock:])
	pad := int(plain[len(plain)-1])
	// The spec allows 0..15 pad bytes; 16 is tolerated for BMCs that always
	// pad, as long as it fits.
	if pad > aesBlock || pad+1 > len(plain) {
		return nil, errBadCiphertext
	}
	end := len(plain) - 1 - pad
	for i, b := range plain[end : len(plain)-1] {
		if b != byte(i+1) {
			return nil, errBadCiphertext
		}
	}
	return plain[:end], nil
}
