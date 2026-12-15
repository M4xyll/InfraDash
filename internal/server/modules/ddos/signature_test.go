package ddos

import (
	"strconv"
	"testing"
	"time"
)

// Reference values computed independently (Python hashlib/hmac).
func TestOVHSignatureKnownVector(t *testing.T) {
	got := ovhSignature("EXAMPLEapplicationSecret", "EXAMPLEconsumerKey", "GET",
		"https://eu.api.ovh.com/1.0/ip/203.0.113.0%2F24/mitigation?auto=true", "", 1700000000)
	const want = "$1$b604b415b3aa4e0412e6b048f8777731a71b13c0"
	if got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
}

func TestIPPathEscapesCIDR(t *testing.T) {
	if got := ipPath("203.0.113.0/24", "mitigation", "203.0.113.7", "stats"); got != "/ip/203.0.113.0%2F24/mitigation/203.0.113.7/stats" {
		t.Fatalf("ipPath = %s", got)
	}
}

func TestSignWebhookKnownVector(t *testing.T) {
	got := SignWebhook("super-secret-signing-key", "1700000000", []byte(`{"events":[]}`))
	const want = "sha256=8b0e2b426264a436abe034738aa315bea3bc9e67359ca4a63df5cdcd80fc6c5d"
	if got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
}

func TestVerifyWebhook(t *testing.T) {
	const secret = "super-secret-signing-key"
	body := []byte(`{"events":[{"id":"a","ip":"203.0.113.7","status":"active"}]}`)
	now := time.Unix(1_700_000_000, 0)
	ts := strconv.FormatInt(now.Unix(), 10)
	good := SignWebhook(secret, ts, body)

	tests := []struct {
		name      string
		secret    string
		body      []byte
		ts, sig   string
		now       time.Time
		wantError error
	}{
		{"valid", secret, body, ts, good, now, nil},
		{"valid uppercase hex and prefix", secret, body, ts, "SHA256=" + upperHex(good[7:]), now, nil},
		{"skew within window", secret, body, ts, good, now.Add(299 * time.Second), nil},
		{"clock behind within window", secret, body, ts, good, now.Add(-299 * time.Second), nil},
		{"replay after window", secret, body, ts, good, now.Add(301 * time.Second), errStaleTimestamp},
		{"timestamp from the future", secret, body, ts, good, now.Add(-301 * time.Second), errStaleTimestamp},
		{"tampered body", secret, append([]byte{' '}, body...), ts, good, now, errBadSignature},
		{"wrong secret", "other-secret-0123456789", body, ts, good, now, errBadSignature},
		{"timestamp not covered", secret, body, strconv.FormatInt(now.Unix()+1, 10), good, now, errBadSignature},
		{"missing signature", secret, body, ts, "", now, errMissingSignature},
		{"missing timestamp", secret, body, "", good, now, errMissingSignature},
		{"no secret configured", "", body, ts, good, now, errMissingSignature},
		{"non numeric timestamp", secret, body, "17e8", good, now, errBadTimestamp},
		{"negative timestamp", secret, body, "-1700000000", good, now, errBadTimestamp},
		{"bad prefix", secret, body, ts, "sha1=" + good[7:], now, errBadSignature},
		{"short hex", secret, body, ts, good[:len(good)-2], now, errBadSignature},
		{"not hex", secret, body, ts, "sha256=zz" + good[9:], now, errBadSignature},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := verifyWebhook(tc.secret, tc.body, tc.ts, tc.sig, tc.now)
			if err != tc.wantError {
				t.Fatalf("verifyWebhook() = %v, want %v", err, tc.wantError)
			}
		})
	}
}

func upperHex(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}
