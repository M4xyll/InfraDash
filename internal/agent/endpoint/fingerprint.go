package endpoint

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// ErrFingerprintMismatch is matched (errors.Is) by *FingerprintMismatchError.
var ErrFingerprintMismatch = errors.New("TLS certificate fingerprint mismatch")

// FingerprintMismatchError reports that the server presented a certificate
// other than the pinned one. Got is the presented fingerprint: public
// information, shown so an administrator can update a legitimately renewed
// certificate.
type FingerprintMismatchError struct {
	Got string
}

// Error implements error.
func (e *FingerprintMismatchError) Error() string {
	if e.Got == "" {
		return ErrFingerprintMismatch.Error() + ": no certificate presented"
	}
	return ErrFingerprintMismatch.Error() + ": server presented " + e.Got
}

// Is makes errors.Is(err, ErrFingerprintMismatch) work.
func (e *FingerprintMismatchError) Is(target error) bool { return target == ErrFingerprintMismatch }

// ParseFingerprint decodes a SHA-256 certificate fingerprint: 64 hex digits,
// colons optional, any case (the format printed by
// "openssl x509 -noout -fingerprint -sha256"). These are the same rules as
// pkg/proxmox so one value can be pasted in either place.
func ParseFingerprint(s string) ([]byte, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(s), ":", "")
	if len(clean) != 2*sha256.Size {
		return nil, fmt.Errorf("%w: TLS fingerprint must be a SHA-256 digest (64 hex digits, colons optional)", ErrInvalid)
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil, fmt.Errorf("%w: TLS fingerprint is not valid hex", ErrInvalid)
	}
	return b, nil
}

// FormatFingerprint renders a digest as upper-case colon-separated hex.
func FormatFingerprint(sum []byte) string {
	var b strings.Builder
	b.Grow(len(sum) * 3)
	for i, v := range sum {
		if i > 0 {
			b.WriteByte(':')
		}
		fmt.Fprintf(&b, "%02X", v)
	}
	return b.String()
}

// CertificateFingerprint returns the formatted SHA-256 fingerprint of a
// certificate's DER encoding.
func CertificateFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return FormatFingerprint(sum[:])
}

// TLSConfig returns the client TLS configuration. Without a pin, the server
// certificate is verified normally against the system roots. With a pin, only
// a leaf certificate whose SHA-256 matches is accepted (constant-time
// comparison); chain and host name checks are replaced, not merely skipped,
// because VerifyConnection runs on every handshake, resumed ones included.
func TLSConfig(fingerprint string) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if strings.TrimSpace(fingerprint) == "" {
		return cfg, nil
	}
	pin, err := ParseFingerprint(fingerprint)
	if err != nil {
		return nil, err
	}
	cfg.InsecureSkipVerify = true // replaced by the pin check below
	cfg.VerifyConnection = pinVerifier(pin)
	return cfg, nil
}

// pinVerifier accepts a connection only when the leaf certificate matches pin.
func pinVerifier(pin []byte) func(tls.ConnectionState) error {
	want := append([]byte(nil), pin...)
	return func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return &FingerprintMismatchError{}
		}
		got := sha256.Sum256(cs.PeerCertificates[0].Raw)
		if subtle.ConstantTimeCompare(got[:], want) != 1 {
			return &FingerprintMismatchError{Got: FormatFingerprint(got[:])}
		}
		return nil
	}
}
