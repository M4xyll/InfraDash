package auth

import (
	"bytes"
	"regexp"
	"testing"
)

func TestGenerateRecoveryCodes(t *testing.T) {
	codes, hashes, err := generateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 || len(hashes) != 10 {
		t.Fatalf("got %d codes, %d hashes", len(codes), len(hashes))
	}
	re := regexp.MustCompile(`^[a-z2-7]{4}-[a-z2-7]{4}-[a-z2-7]{2}$`)
	seen := map[string]bool{}
	for i, c := range codes {
		if !re.MatchString(c) {
			t.Errorf("code %q has the wrong format", c)
		}
		if seen[c] {
			t.Errorf("duplicate code %q", c)
		}
		seen[c] = true
		if !bytes.Equal(hashRecoveryCode(c), hashes[i]) {
			t.Errorf("hash mismatch for %q", c)
		}
		if len(hashes[i]) != 32 {
			t.Errorf("hash must be sha256")
		}
	}
}

func TestNormalizeRecoveryCode(t *testing.T) {
	want := "abcd-efgh-23"
	for _, in := range []string{"abcd-efgh-23", "ABCD-EFGH-23", " abcd efgh 23 ", "abcdefgh23", "AbCd-eFgH-23"} {
		got, ok := normalizeRecoveryCode(in)
		if !ok || got != want {
			t.Errorf("normalizeRecoveryCode(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "abcd-efgh-2", "abcd-efgh-234", "abcd-efgh-18", "abcd-efgh-2!", "123456"} {
		if _, ok := normalizeRecoveryCode(in); ok {
			t.Errorf("normalizeRecoveryCode(%q) accepted", in)
		}
	}
}
