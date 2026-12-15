package steps

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// errFingerprintMismatch is returned when the pinned certificate does not match.
var errFingerprintMismatch = errors.New("server certificate does not match the pinned --tls-fingerprint")

// newHTTPClient builds the client used to talk to the InfraDash server:
// TLS ≥ 1.2, optional leaf-certificate pinning, no downgrade to plain HTTP
// on redirects, bounded redirects and timeouts. Individual requests carry
// their own context deadlines.
func newHTTPClient(sys *System, opts Options) (*http.Client, error) {
	transport := sys.Transport
	if transport == nil {
		t, err := pinnedTransport(opts.TLSFingerprint)
		if err != nil {
			return nil, err
		}
		transport = t
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" && via[0].URL.Scheme == "https" {
				return errors.New("refusing redirect from https to plain http")
			}
			if req.URL.Scheme == "http" && !opts.InsecureHTTP {
				return errors.New("refusing redirect to plain http (use --insecure-http to allow)")
			}
			return nil
		},
	}, nil
}

func pinnedTransport(fingerprint string) (*http.Transport, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if fingerprint != "" {
		want, err := NormalizeFingerprint(fingerprint)
		if err != nil {
			return nil, fmt.Errorf("--tls-fingerprint: %w", err)
		}
		wantBytes, _ := hex.DecodeString(want)
		// The pin replaces CA validation (self-signed certificates are the
		// main use case), so the chain check is skipped and the leaf
		// fingerprint is verified instead, in constant time.
		tlsCfg.InsecureSkipVerify = true //nolint:gosec // replaced by VerifyConnection pinning
		tlsCfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errFingerprintMismatch
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(sum[:], wantBytes) != 1 {
				return errFingerprintMismatch
			}
			return nil
		}
	}
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		ExpectContinueTimeout: time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}, nil
}
