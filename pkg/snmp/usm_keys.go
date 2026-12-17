package snmp

import (
	"crypto/sha1"
	"crypto/sha256"
	"hash"
)

// newHash returns the hash function of an authentication protocol. Both the
// key derivation and the HMAC use it (RFC 3414 A.2, RFC 7860 §4.1).
func (p AuthProtocol) newHash() func() hash.Hash {
	if p == AuthSHA256 {
		return sha256.New
	}
	return sha1.New
}

// macLen is the truncated HMAC length carried in msgAuthenticationParameters:
// HMAC-SHA-96 (RFC 3414 §7) and HMAC-SHA-256-192 (RFC 7860 §4.2.1).
func (p AuthProtocol) macLen() int {
	if p == AuthSHA256 {
		return 24
	}
	return 12
}

// passwordKeyLen is how much of the password is hashed (RFC 3414 A.2): the
// fixed 1 MiB expansion is what makes dictionary attacks on a captured
// message expensive.
const passwordKeyLen = 1 << 20

// passwordToKey derives Ku from a password (RFC 3414 A.2.2): hash the password
// repeated to fill exactly 1 MiB. The caller guarantees a non-empty password.
func passwordToKey(newHash func() hash.Hash, password []byte) []byte {
	// The stream is periodic in len(password), so one 64-octet window into a
	// buffer of password repeated past len(password)+64 can produce every
	// chunk without building the full megabyte.
	rep := make([]byte, 0, 2*len(password)+64)
	for len(rep) < len(password)+64 {
		rep = append(rep, password...)
	}
	h := newHash()
	off := 0
	for n := 0; n < passwordKeyLen; n += 64 {
		h.Write(rep[off : off+64])
		off = (off + 64) % len(password)
	}
	clear(rep)
	return h.Sum(nil)
}

// localizeKey binds Ku to one authoritative engine: Kul = H(Ku || engineID || Ku)
// (RFC 3414 §2.6), so a key captured from one agent is useless on another.
func localizeKey(newHash func() hash.Hash, ku, engineID []byte) []byte {
	h := newHash()
	h.Write(ku)
	h.Write(engineID)
	h.Write(ku)
	return h.Sum(nil)
}

// usmKeys holds the localized keys of one Get. They live only for the
// duration of that call and are wiped afterwards.
type usmKeys struct {
	auth []byte
	priv []byte // AES-128 key, nil without privacy
}

// deriveKeys computes the localized auth key and, with privacy, the AES-128
// key: the first 16 octets of the privacy password localized with the AUTH
// protocol's hash (RFC 3826 §3.1.2.1, RFC 7860 for SHA-256).
func deriveKeys(cfg Config, engineID []byte) usmKeys {
	var k usmKeys
	if !cfg.usesAuth() {
		return k
	}
	h := cfg.AuthProtocol.newHash()
	ku := passwordToKey(h, []byte(cfg.AuthPassword))
	k.auth = localizeKey(h, ku, engineID)
	clear(ku)
	if cfg.usesPriv() {
		ku = passwordToKey(h, []byte(cfg.PrivPassword))
		kul := localizeKey(h, ku, engineID)
		k.priv = append([]byte(nil), kul[:16]...)
		clear(ku)
		clear(kul)
	}
	return k
}

func (k *usmKeys) wipe() {
	clear(k.auth)
	clear(k.priv)
}
