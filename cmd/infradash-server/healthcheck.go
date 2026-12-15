package main

import (
	"bytes"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"
)

const healthcheckTimeout = 5 * time.Second

// runHealthcheck probes GET /healthz on the local listener. It only reads the
// variables it needs (listen address, TLS certificate) so it works in
// minimal images without the full configuration being valid.
func runHealthcheck(getenv func(string) string, stderr io.Writer) int {
	if err := probeHealth(getenv); err != nil {
		fmt.Fprintf(stderr, "infradash-server: unhealthy: %v\n", err)
		return exitError
	}
	return exitOK
}

func probeHealth(getenv func(string) string) error {
	listen, err := envOrFile(getenv, "INFRADASH_LISTEN")
	if err != nil {
		return err
	}
	if listen == "" {
		listen = ":8080"
	}
	certFile, err := envOrFile(getenv, "INFRADASH_TLS_CERT")
	if err != nil {
		return err
	}
	keyFile, err := envOrFile(getenv, "INFRADASH_TLS_KEY")
	if err != nil {
		return err
	}
	useTLS := certFile != "" && keyFile != ""

	url, err := healthURL(listen, useTLS)
	if err != nil {
		return err
	}
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	if useTLS {
		tlsCfg, err := pinnedTLSConfig(certFile)
		if err != nil {
			return err
		}
		transport.TLSClientConfig = tlsCfg
	}
	client := &http.Client{Timeout: healthcheckTimeout, Transport: transport}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", url, resp.StatusCode)
	}
	return nil
}

// healthURL targets the listen address, replacing wildcard hosts by the
// loopback address.
func healthURL(listen string, useTLS bool) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", fmt.Errorf("invalid INFRADASH_LISTEN %q: %w", listen, err)
	}
	if ip, err := netip.ParseAddr(host); host == "" || (err == nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/healthz", nil
}

// pinnedTLSConfig trusts exactly the server's own certificate (the leaf of
// certFile) instead of the system roots: the probe connects to a loopback
// address the certificate is not issued for, so hostname verification is
// replaced by certificate pinning.
func pinnedTLSConfig(certFile string) (*tls.Config, error) {
	data, err := os.ReadFile(certFile)
	if err != nil {
		return nil, fmt.Errorf("read TLS certificate: %w", err)
	}
	block, rest := pem.Decode(data)
	for block != nil && block.Type != "CERTIFICATE" {
		block, rest = pem.Decode(rest)
	}
	if block == nil {
		return nil, errors.New("no certificate found in INFRADASH_TLS_CERT")
	}
	leaf := block.Bytes
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// Chain/hostname verification is replaced by the exact pin below;
		// VerifyConnection runs even when InsecureSkipVerify is set.
		InsecureSkipVerify: true, //nolint:gosec // pinned in VerifyConnection
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || !bytes.Equal(cs.PeerCertificates[0].Raw, leaf) {
				return errors.New("server certificate does not match INFRADASH_TLS_CERT")
			}
			return nil
		},
	}, nil
}

// envOrFile returns NAME, or the trimmed content of the file named by
// NAME_FILE (same convention as the server configuration).
func envOrFile(getenv func(string) string, name string) (string, error) {
	if v := getenv(name); v != "" {
		return strings.TrimSpace(v), nil
	}
	if path := getenv(name + "_FILE"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("%s_FILE: %w", name, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return "", nil
}
