package demo

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"path/filepath"
	"time"

	"github.com/infradash/infradash/internal/installer/steps"
)

// populate lays out a believable Proxmox VE 8 node with Docker.
func populate(fsys *demoFS, p steps.Paths) error {
	for _, dir := range []string{p.SystemdRunDir, "/usr/local/bin", "/usr/sbin", "/etc/systemd/system",
		filepath.Dir(p.PVECert), filepath.Dir(p.DockerSocket), filepath.Dir(p.Log)} {
		if err := fsys.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	cert, err := selfSignedPEM(Hostname)
	if err != nil {
		return err
	}
	files := map[string][]byte{
		p.OSRelease:         []byte("PRETTY_NAME=\"Debian GNU/Linux 12 (bookworm) · Proxmox VE 8.3\"\nNAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\n"),
		p.Passwd:            []byte("root:x:0:0:root:/root:/bin/bash\nwww-data:x:33:33:www-data:/var/www:/usr/sbin/nologin\n"),
		p.Group:             []byte("root:x:0:\nwww-data:x:33:\ndocker:x:998:\n"),
		"/usr/sbin/nologin": nil,
		p.PVECert:           cert,
	}
	for name, data := range files {
		if err := fsys.WriteFileAtomic(name, data, 0o644); err != nil {
			return err
		}
	}
	return makeSocket(fsys, p.DockerSocket)
}

// makeSocket leaves a real unix socket file behind, so detection code sees
// exactly what it sees on a Docker host.
func makeSocket(fsys *demoFS, name string) error {
	real := filepath.Join(fsys.Root, name)
	l, err := net.Listen("unix", real)
	if err != nil {
		// Socket paths are limited to ~108 bytes; Docker simply stays
		// undetected in that unlikely case.
		return nil
	}
	if ul, ok := l.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	return l.Close()
}

// selfSignedPEM generates the node certificate the Proxmox step pins.
func selfSignedPEM(cn string) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn, Organization: []string{"PVE Cluster Node"}},
		DNSNames:     []string{cn, "localhost"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().Add(2 * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}
