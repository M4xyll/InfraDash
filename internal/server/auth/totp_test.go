package auth

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func codeAt(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	c, err := totp.GenerateCodeCustom(secret, at, totpOpts)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewTOTPKey(t *testing.T) {
	secret, raw, err := newTOTPKey("Home:Lab", "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) != 32 { // 20 bytes base32 without padding
		t.Fatalf("unexpected secret length %d", len(secret))
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme != "otpauth" || u.Host != "totp" || q.Get("secret") != secret ||
		q.Get("issuer") != "Home Lab" || q.Get("digits") != "6" || q.Get("period") != "30" || q.Get("algorithm") != "SHA1" {
		t.Fatalf("unexpected otpauth URL %q", raw)
	}
	if !strings.HasSuffix(u.Path, "Home Lab:alice") {
		t.Fatalf("unexpected label %q", u.Path)
	}
}

func TestMatchTOTPWindow(t *testing.T) {
	secret, _, err := newTOTPKey("InfraDash", "bob")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 10, 0, 15, 0, time.UTC)
	cur := totpStep(now)
	cases := []struct {
		name string
		at   time.Time
		ok   bool
		step int64
	}{
		{"current", now, true, cur},
		{"previous step", now.Add(-30 * time.Second), true, cur - 1},
		{"next step", now.Add(30 * time.Second), true, cur + 1},
		{"two steps old", now.Add(-60 * time.Second), false, 0},
		{"two steps ahead", now.Add(60 * time.Second), false, 0},
	}
	for _, c := range cases {
		step, ok := matchTOTP(secret, codeAt(t, secret, c.at), now)
		if ok != c.ok || (ok && step != c.step) {
			t.Errorf("%s: ok=%v step=%d, want ok=%v step=%d", c.name, ok, step, c.ok, c.step)
		}
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef", "12 456"} {
		if _, ok := matchTOTP(secret, bad, now); ok {
			t.Errorf("malformed code %q accepted", bad)
		}
	}
}

func TestReplayGuard(t *testing.T) {
	g := newReplayGuard()
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	if !g.Accept("u1", 100, now) {
		t.Fatal("first use rejected")
	}
	if g.Accept("u1", 100, now) {
		t.Fatal("replay of the same step accepted")
	}
	if g.Accept("u1", 99, now) {
		t.Fatal("older step accepted after a newer one")
	}
	if !g.Accept("u2", 100, now) {
		t.Fatal("other users must not be affected")
	}
	if !g.Accept("u1", 101, now) {
		t.Fatal("newer step rejected")
	}
	// After the TTL the entry is forgotten (a replay would fail matchTOTP anyway).
	later := now.Add(replayTTL + time.Second)
	g.Sweep(later)
	if _, ok := g.last["u1"]; ok {
		t.Fatal("sweep did not remove expired entry")
	}
	g.Forget("u2")
	if _, ok := g.last["u2"]; ok {
		t.Fatal("forget did not remove entry")
	}
}

func TestVerifyTOTPCodeRejectsReplay(t *testing.T) {
	env := newTestEnv(t)
	secret, _, err := newTOTPKey("InfraDash", "carol")
	if err != nil {
		t.Fatal(err)
	}
	enc, err := env.svc.box.Encrypt([]byte(secret), totpAAD("user-1"))
	if err != nil {
		t.Fatal(err)
	}
	code := codeAt(t, secret, env.clock.Now())
	ok, err := env.svc.verifyTOTPCode("user-1", enc, code)
	if err != nil || !ok {
		t.Fatalf("first use: ok=%v err=%v", ok, err)
	}
	ok, err = env.svc.verifyTOTPCode("user-1", enc, code)
	if err != nil || ok {
		t.Fatalf("replay: ok=%v err=%v", ok, err)
	}
	env.clock.Advance(30 * time.Second)
	ok, err = env.svc.verifyTOTPCode("user-1", enc, codeAt(t, secret, env.clock.Now()))
	if err != nil || !ok {
		t.Fatalf("next code: ok=%v err=%v", ok, err)
	}
	// The ciphertext is bound to its user: it cannot be moved to another row.
	if _, err := env.svc.verifyTOTPCode("user-2", enc, code); err == nil {
		t.Fatal("secret decrypted with another user's AAD")
	}
}

func TestNormalizeOTPInput(t *testing.T) {
	if got := normalizeOTPInput(" 123 456 "); got != "123456" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeOTPInput("abcd-efgh-ij"); got != "abcdefghij" {
		t.Fatalf("got %q", got)
	}
}
