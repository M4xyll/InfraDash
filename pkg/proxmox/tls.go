package proxmox

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// ParseFingerprint decodes a SHA-256 certificate fingerprint written as 64 hex
// digits, with or without colons, in any case (the format printed by
// "openssl x509 -noout -fingerprint -sha256" and the Proxmox GUI).
func ParseFingerprint(s string) ([]byte, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(s), ":", "")
	if len(clean) != 2*sha256.Size {
		return nil, fmt.Errorf("%w: TLS fingerprint must be a SHA-256 digest (64 hex digits)", ErrInvalidOptions)
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil, fmt.Errorf("%w: TLS fingerprint is not valid hex", ErrInvalidOptions)
	}
	return b, nil
}

// FormatFingerprint renders a digest as upper-case colon-separated hex
// ("AB:CD:..."), the format shown by Proxmox.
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

// CertificateFingerprint returns the SHA-256 fingerprint of a certificate's DER
// encoding, formatted with FormatFingerprint.
func CertificateFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return FormatFingerprint(sum[:])
}

// pinVerifier accepts a connection only when the leaf certificate matches pin.
// It runs for every handshake (full or resumed) because it is installed as
// tls.Config.VerifyConnection, which crypto/tls calls even with
// InsecureSkipVerify=true.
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

// buildTLSConfig returns the client TLS configuration for a mode.
func buildTLSConfig(mode tlsMode, fingerprint string) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	switch mode {
	case tlsModePinned:
		pin, err := ParseFingerprint(fingerprint)
		if err != nil {
			return nil, err
		}
		// Chain/hostname verification is replaced (not skipped) by the pin check:
		// VerifyConnection rejects every certificate except the pinned one.
		cfg.InsecureSkipVerify = true
		cfg.VerifyConnection = pinVerifier(pin)
	case tlsModeInsecure:
		cfg.InsecureSkipVerify = true
	case tlsModeVerify, tlsModePlainHTTP:
		// Standard verification; ServerName is filled in by net/http.
	}
	return cfg, nil
}

// newTransport builds a dedicated transport so settings never leak to or from
// http.DefaultTransport.
func newTransport(tlsCfg *tls.Config, timeout time.Duration) *http.Transport {
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
	}
}

// ProbeFingerprint connects to an https endpoint WITHOUT trusting it and returns
// the SHA-256 fingerprint of the presented leaf certificate. It is meant for
// "trust on first use" flows where an administrator confirms the value before
// it is pinned; never use the result without that confirmation.
func ProbeFingerprint(ctx context.Context, baseURL string, timeout time.Duration) (string, error) {
	u, err := normalizeBaseURL(baseURL)
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("%w: fingerprint probing requires https", ErrInvalidOptions)
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "443")
	}
	var leaf string
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: timeout},
		Config: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, // nothing is sent over this connection
			VerifyConnection: func(cs tls.ConnectionState) error {
				if len(cs.PeerCertificates) == 0 {
					return errors.New("proxmox: server presented no certificate")
				}
				leaf = CertificateFingerprint(cs.PeerCertificates[0])
				return nil
			},
		},
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return "", fmt.Errorf("proxmox: probe %s: %w", u.Host, err)
	}
	_ = conn.Close()
	return leaf, nil
}
