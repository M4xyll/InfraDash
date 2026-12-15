package app

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
)

// certCheckInterval is how often the certificate files are checked for
// renewal (e.g. by certbot) so that rotation needs no restart.
const certCheckInterval = time.Minute

// newTLSConfig returns a modern TLS configuration: TLS 1.2 minimum with
// forward-secret AEAD suites only (TLS 1.3 suites are not configurable and all
// secure), Go's default curve preferences (hybrid post-quantum key exchange
// included) and a certificate reloaded when its files change.
func newTLSConfig(certFile, keyFile string, log *slog.Logger) (*tls.Config, error) {
	kp, err := newKeypairReloader(certFile, keyFile, log)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
		},
		GetCertificate: kp.getCertificate,
	}, nil
}

// keypairReloader serves a certificate and reloads it when the files change.
// A failed reload keeps the previous certificate.
type keypairReloader struct {
	certFile, keyFile string
	log               *slog.Logger

	mu      sync.Mutex
	cert    *tls.Certificate
	certMod time.Time
	keyMod  time.Time
	checked time.Time
}

func newKeypairReloader(certFile, keyFile string, log *slog.Logger) (*keypairReloader, error) {
	k := &keypairReloader{certFile: certFile, keyFile: keyFile, log: log}
	if err := k.load(); err != nil {
		return nil, err
	}
	return k, nil
}

func (k *keypairReloader) getCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if time.Since(k.checked) >= certCheckInterval {
		k.checked = time.Now()
		if k.changedLocked() {
			if err := k.loadLocked(); err != nil {
				k.log.Error("TLS certificate reload failed, keeping the previous one", "err", err)
			} else {
				k.log.Info("TLS certificate reloaded")
			}
		}
	}
	return k.cert, nil
}

func (k *keypairReloader) load() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.checked = time.Now()
	return k.loadLocked()
}

func (k *keypairReloader) loadLocked() error {
	certMod, keyMod, err := k.modTimes()
	if err != nil {
		return err
	}
	cert, err := tls.LoadX509KeyPair(k.certFile, k.keyFile)
	if err != nil {
		return fmt.Errorf("load TLS key pair: %w", err)
	}
	k.cert, k.certMod, k.keyMod = &cert, certMod, keyMod
	return nil
}

func (k *keypairReloader) changedLocked() bool {
	certMod, keyMod, err := k.modTimes()
	return err == nil && (!certMod.Equal(k.certMod) || !keyMod.Equal(k.keyMod))
}

func (k *keypairReloader) modTimes() (time.Time, time.Time, error) {
	ci, err := os.Stat(k.certFile)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("TLS certificate: %w", err)
	}
	ki, err := os.Stat(k.keyFile)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("TLS key: %w", err)
	}
	return ci.ModTime(), ki.ModTime(), nil
}
