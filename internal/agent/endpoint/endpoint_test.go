package endpoint

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"strings"
	"testing"
)

func TestNormalizeServerURL(t *testing.T) {
	tests := []struct {
		raw       string
		allowHTTP bool
		want      string
		wantErr   string
	}{
		{raw: "https://dash.example.com", want: "https://dash.example.com"},
		{raw: "  https://Dash.Example.com/  ", want: "https://dash.example.com"},
		{raw: "https://dash.example.com:8443/infradash/", want: "https://dash.example.com:8443/infradash"},
		{raw: "https://[2001:db8::1]:8443", want: "https://[2001:db8::1]:8443"},
		{raw: "http://10.0.0.5:8080", allowHTTP: true, want: "http://10.0.0.5:8080"},
		{raw: "http://10.0.0.5:8080", wantErr: "plain http"},
		{raw: "", wantErr: "required"},
		{raw: "ftp://dash.example.com", wantErr: "https://"},
		{raw: "dash.example.com", wantErr: "https://"},
		{raw: "https://", wantErr: "no host"},
		{raw: "https://user:pass@dash.example.com", wantErr: "credentials"},
		{raw: "https://dash.example.com/?x=1", wantErr: "query"},
		{raw: "https://dash.example.com/#frag", wantErr: "query"},
		{raw: "https://dash.example.com:0", wantErr: "port"},
		{raw: "https://dash.example.com:99999", wantErr: "port"},
		{raw: "https://" + strings.Repeat("a", 3000) + ".com", wantErr: "too long"},
	}
	for _, tt := range tests {
		got, err := NormalizeServerURL(tt.raw, tt.allowHTTP)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("NormalizeServerURL(%q) error = %v, want containing %q", tt.raw, err, tt.wantErr)
			}
			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Errorf("NormalizeServerURL(%q) error does not wrap ErrInvalid", tt.raw)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("NormalizeServerURL(%q) = %q, %v; want %q", tt.raw, got, err, tt.want)
		}
	}
}

func TestIsHTTP(t *testing.T) {
	if !IsHTTP("http://a") || IsHTTP("https://a") {
		t.Fatal("IsHTTP misclassifies schemes")
	}
}

func TestParseFingerprint(t *testing.T) {
	hex64 := strings.Repeat("ab", 32)
	colon := strings.TrimSuffix(strings.Repeat("AB:", 32), ":")
	for _, in := range []string{hex64, strings.ToUpper(hex64), colon, " " + colon + " "} {
		b, err := ParseFingerprint(in)
		if err != nil || len(b) != 32 || b[0] != 0xab {
			t.Errorf("ParseFingerprint(%q) = %x, %v", in, b, err)
		}
	}
	for _, in := range []string{"", "abcd", strings.Repeat("zz", 32), strings.Repeat("ab", 33)} {
		if _, err := ParseFingerprint(in); err == nil {
			t.Errorf("ParseFingerprint(%q) accepted", in)
		}
	}
	if got := FormatFingerprint([]byte{0x0a, 0xff}); got != "0A:FF" {
		t.Errorf("FormatFingerprint = %q", got)
	}
}

func TestTLSConfig(t *testing.T) {
	cfg, err := TLSConfig("")
	if err != nil || cfg.InsecureSkipVerify || cfg.VerifyConnection != nil || cfg.MinVersion != tls.VersionTLS12 {
		t.Fatalf("unpinned config = %+v, %v", cfg, err)
	}
	if _, err := TLSConfig("nope"); err == nil {
		t.Fatal("invalid pin accepted")
	}

	cert := &x509.Certificate{Raw: []byte("leaf-certificate-der")}
	pin := CertificateFingerprint(cert)
	cfg, err = TLSConfig(strings.ToLower(pin))
	if err != nil || cfg.VerifyConnection == nil {
		t.Fatalf("pinned config: %v", err)
	}
	if err := cfg.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}); err != nil {
		t.Fatalf("matching certificate rejected: %v", err)
	}
	other := &x509.Certificate{Raw: []byte("other")}
	err = cfg.VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{other}})
	var mismatch *FingerprintMismatchError
	if !errors.As(err, &mismatch) || !errors.Is(err, ErrFingerprintMismatch) || mismatch.Got != CertificateFingerprint(other) {
		t.Fatalf("mismatch error = %v", err)
	}
	if err := cfg.VerifyConnection(tls.ConnectionState{}); !errors.Is(err, ErrFingerprintMismatch) {
		t.Fatalf("no certificate: %v", err)
	}
}
