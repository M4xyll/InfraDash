package proxmox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestFingerprintPinning(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	right := CertificateFingerprint(f.srv.Certificate())

	t.Run("right pin passes", func(t *testing.T) {
		for _, pin := range []string{right, strings.ToLower(right), strings.ReplaceAll(right, ":", "")} {
			opts := f.pinnedOptions()
			opts.FingerprintSHA256 = pin
			c, err := New(opts)
			if err != nil {
				t.Fatalf("New(%q): %v", pin, err)
			}
			if _, err := c.Version(context.Background()); err != nil {
				t.Fatalf("Version with pin %q: %v", pin, err)
			}
		}
	})

	t.Run("wrong pin fails", func(t *testing.T) {
		wrong := sha256.Sum256([]byte("another certificate"))
		opts := f.pinnedOptions()
		opts.FingerprintSHA256 = hex.EncodeToString(wrong[:])
		opts.VerifyTLS = true          // must not weaken the pin
		opts.InsecureSkipVerify = true // must not bypass the pin
		hitsBefore := f.hitCount("/version")
		c, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Version(context.Background())
		if !errors.Is(err, ErrFingerprintMismatch) {
			t.Fatalf("error = %v, want ErrFingerprintMismatch", err)
		}
		if !strings.Contains(err.Error(), right) {
			t.Errorf("mismatch error should show the presented fingerprint: %v", err)
		}
		if strings.Contains(err.Error(), testSecret) {
			t.Fatalf("error leaks the secret: %v", err)
		}
		if f.hitCount("/version") != hitsBefore {
			t.Fatal("request reached the server despite the pin mismatch")
		}
	})

	t.Run("self-signed without pin fails with VerifyTLS", func(t *testing.T) {
		opts := f.pinnedOptions()
		opts.FingerprintSHA256 = ""
		opts.VerifyTLS = true
		c, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Version(context.Background())
		if err == nil || !strings.Contains(err.Error(), "certificate") {
			t.Fatalf("error = %v, want certificate verification error", err)
		}
		if strings.Contains(err.Error(), testSecret) {
			t.Fatalf("error leaks the secret: %v", err)
		}
	})

	t.Run("explicit insecure mode connects", func(t *testing.T) {
		opts := f.pinnedOptions()
		opts.FingerprintSHA256 = ""
		opts.InsecureSkipVerify = true
		c, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Version(context.Background()); err != nil {
			t.Fatalf("Version: %v", err)
		}
	})
}

func TestParseFingerprint(t *testing.T) {
	sum := sha256.Sum256([]byte("x"))
	upper := FormatFingerprint(sum[:])
	for _, in := range []string{upper, strings.ToLower(upper), strings.ReplaceAll(upper, ":", ""), "  " + upper + "\n"} {
		got, err := ParseFingerprint(in)
		if err != nil {
			t.Fatalf("ParseFingerprint(%q): %v", in, err)
		}
		if string(got) != string(sum[:]) {
			t.Fatalf("ParseFingerprint(%q) mismatch", in)
		}
	}
	for _, bad := range []string{"", "AB", upper[:len(upper)-3], strings.Repeat("G", 64), upper + ":00"} {
		if _, err := ParseFingerprint(bad); !errors.Is(err, ErrInvalidOptions) {
			t.Errorf("ParseFingerprint(%q) error = %v, want ErrInvalidOptions", bad, err)
		}
	}
	if len(upper) != 95 || strings.ToUpper(upper) != upper {
		t.Errorf("FormatFingerprint = %q", upper)
	}
}

func TestProbeFingerprint(t *testing.T) {
	f := newFakePVE(t, nil)
	got, err := ProbeFingerprint(context.Background(), f.srv.URL, 5*time.Second)
	if err != nil {
		t.Fatalf("ProbeFingerprint: %v", err)
	}
	if want := CertificateFingerprint(f.srv.Certificate()); got != want {
		t.Fatalf("ProbeFingerprint = %s, want %s", got, want)
	}
	if _, err := ProbeFingerprint(context.Background(), "http://127.0.0.1:1", time.Second); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("ProbeFingerprint(http) error = %v, want ErrInvalidOptions", err)
	}
}
