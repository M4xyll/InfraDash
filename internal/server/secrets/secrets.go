// Package secrets provides authenticated encryption of secrets stored in the
// database (AES-256-GCM) and helpers for random tokens and token hashing.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"math/big"
)

const version byte = 1

// ErrDecrypt is returned for any decryption failure (tampering, wrong key...).
var ErrDecrypt = errors.New("secrets: cannot decrypt value")

// Box encrypts and decrypts values with a 32-byte key.
type Box struct {
	aead cipher.AEAD
}

// NewBox creates a Box from a 32-byte key.
func NewBox(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("secrets: key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Encrypt seals plaintext. aad binds the ciphertext to its context (e.g.
// "integration:<id>") so it cannot be copied to another row; pass the same aad
// to Decrypt. Output: version(1) | nonce(12) | ciphertext+tag.
func (b *Box) Encrypt(plaintext, aad []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, 1+len(nonce)+len(plaintext)+b.aead.Overhead())
	out = append(out, version)
	out = append(out, nonce...)
	return b.aead.Seal(out, nonce, plaintext, aad), nil
}

// Decrypt opens a value produced by Encrypt.
func (b *Box) Decrypt(ciphertext, aad []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(ciphertext) < 1+ns+b.aead.Overhead() || ciphertext[0] != version {
		return nil, ErrDecrypt
	}
	pt, err := b.aead.Open(nil, ciphertext[1:1+ns], ciphertext[1+ns:], aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

// EncryptJSON marshals v and encrypts it.
func (b *Box) EncryptJSON(v any, aad []byte) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return b.Encrypt(raw, aad)
}

// DecryptJSON decrypts and unmarshals into v.
func (b *Box) DecryptJSON(ciphertext, aad []byte, v any) error {
	raw, err := b.Decrypt(ciphertext, aad)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// --- tokens ----------------------------------------------------------------

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// RandomString returns n cryptographically random base62 characters.
func RandomString(n int) (string, error) {
	out := make([]byte, n)
	max := big.NewInt(int64(len(base62)))
	for i := range out {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = base62[idx.Int64()]
	}
	return string(out), nil
}

// NewToken returns prefix + 40 random base62 characters (~238 bits).
func NewToken(prefix string) (string, error) {
	s, err := RandomString(40)
	if err != nil {
		return "", err
	}
	return prefix + s, nil
}

// TokenDisplayPrefix returns the first 12 characters of a token for display.
func TokenDisplayPrefix(token string) string {
	if len(token) <= 12 {
		return token
	}
	return token[:12]
}

// HashToken returns SHA-256(token). Tokens are high-entropy, so a fast hash is
// appropriate (passwords use argon2id in the auth package).
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Equal compares two byte slices in constant time.
func Equal(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// EqualString compares two strings in constant time.
func EqualString(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
