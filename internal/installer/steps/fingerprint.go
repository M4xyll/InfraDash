package steps

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

// CertFingerprintPEM returns the SHA-256 fingerprint of the first
// certificate in a PEM bundle, formatted like openssl
// ("AB:CD:…", 32 colon-separated uppercase bytes). The certificate is parsed
// with crypto/x509 so a corrupt file is detected instead of hashed.
func CertFingerprintPEM(data []byte) (string, error) {
	for len(data) > 0 {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return "", fmt.Errorf("parse certificate: %w", err)
		}
		return FormatFingerprint(sha256.Sum256(cert.Raw)), nil
	}
	return "", errors.New("no PEM certificate found")
}

// FormatFingerprint renders a digest as colon-separated uppercase hex.
func FormatFingerprint(sum [32]byte) string {
	var b strings.Builder
	for i, c := range sum {
		if i > 0 {
			b.WriteByte(':')
		}
		fmt.Fprintf(&b, "%02X", c)
	}
	return b.String()
}
