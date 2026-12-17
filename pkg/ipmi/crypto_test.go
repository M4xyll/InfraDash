package ipmi

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"testing"
)

// RFC 2202 / RFC 4231 test case 1: the suites are wired to the right hash.
func TestSuiteHMAC(t *testing.T) {
	key := bytes.Repeat([]byte{0x0b}, 20)
	assertBytes(t, "HMAC-SHA1", suite3.mac(key, []byte("Hi "), []byte("There")),
		unhex(t, "b617318655057264e28bc0b6fb378c8ef146be00"))
	assertBytes(t, "HMAC-SHA256", suite17.mac(key, []byte("Hi There")),
		unhex(t, "b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7"))
	if got := suite3.authCode(key, []byte("Hi There")); len(got) != 12 {
		t.Errorf("HMAC-SHA1-96 length %d", len(got))
	}
	if got := suite17.authCode(key, []byte("Hi There")); len(got) != 16 {
		t.Errorf("HMAC-SHA256-128 length %d", len(got))
	}
}

func TestDeriveKeysLayout(t *testing.T) {
	for _, cs := range []*cipherSuite{&suite3, &suite17} {
		input := []byte("Rm|Rc|role|ulen|name")
		k := cs.deriveKeys([]byte("pw"), input)
		sik := cs.mac([]byte("pw"), input)
		assertBytes(t, "SIK", k.sik, sik)
		assertBytes(t, "K1", k.k1, cs.mac(sik, bytes.Repeat([]byte{1}, 20)))
		assertBytes(t, "AES", k.aes, cs.mac(sik, bytes.Repeat([]byte{2}, 20))[:16])
		k.wipe()
		if !bytes.Equal(k.k1, make([]byte, len(k.k1))) || !bytes.Equal(k.aes, make([]byte, 16)) {
			t.Error("wipe left key material")
		}
	}
}

func TestVerify(t *testing.T) {
	if !verify([]byte{1, 2}, []byte{1, 2}) || verify([]byte{1, 2}, []byte{1, 3}) ||
		verify([]byte{1, 2}, []byte{1}) || verify([]byte{1, 2}, nil) {
		t.Fatal("verify")
	}
}

func TestConfidentialityPadLen(t *testing.T) {
	for n := range 64 {
		pad := confidentialityPadLen(n)
		if pad < 0 || pad > 15 || (n+pad+1)%16 != 0 {
			t.Fatalf("confidentialityPadLen(%d) = %d", n, pad)
		}
	}
}

func TestAESRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 16)
	for n := range 50 {
		msg := bytes.Repeat([]byte{byte(n)}, n)
		enc, err := encryptAESCBC(key, msg)
		if err != nil {
			t.Fatal(err)
		}
		if len(enc)%16 != 0 || len(enc) < 32 {
			t.Fatalf("n=%d: ciphertext length %d", n, len(enc))
		}
		got, err := decryptAESCBC(key, enc)
		if err != nil || !bytes.Equal(got, msg) {
			t.Fatalf("n=%d: % X, %v", n, got, err)
		}
	}
	a, _ := encryptAESCBC(key, []byte("same"))
	b, _ := encryptAESCBC(key, []byte("same"))
	if bytes.Equal(a[:16], b[:16]) {
		t.Fatal("IV reused")
	}
}

// encryptRaw encrypts an already padded plaintext, to build malformed trailers.
func encryptRaw(t *testing.T, key, plain []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	iv := make([]byte, 16)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, plain)
	return append(iv, out...)
}

func TestAESDecryptRejects(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 16)
	badPad := append(bytes.Repeat([]byte{0xAA}, 12), 0x01, 0x03, 0x03, 0x03) // pad bytes must be 01 02 03
	tooLong := append(bytes.Repeat([]byte{0xAA}, 15), 0x20)                  // pad length > block
	cases := map[string][]byte{
		"empty":       nil,
		"iv only":     make([]byte, 16),
		"not aligned": make([]byte, 40),
		"bad pad":     encryptRaw(t, key, badPad),
		"pad too big": encryptRaw(t, key, tooLong),
	}
	for name, enc := range cases {
		if _, err := decryptAESCBC(key, enc); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A 16-byte pad (BMCs that always pad a full block) is tolerated.
	full := append([]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99},
		1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 16)
	if got, err := decryptAESCBC(key, encryptRaw(t, key, full)); err != nil || len(got) != 15 {
		t.Fatalf("16-byte pad: %d bytes, %v", len(got), err)
	}
	if _, err := encryptAESCBCWithIV(key, make([]byte, 8), nil); err == nil {
		t.Fatal("short IV accepted")
	}
}
