package auth

import (
	"crypto/subtle"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// TOTP parameters (RFC 6238 defaults understood by every authenticator app).
const (
	totpPeriod     = 30 // seconds
	totpSkew       = 1  // accepted steps before/after the current one
	totpDigits     = 6
	totpSecretSize = 20 // bytes (160 bits, RFC 4226 recommendation)
)

var totpOpts = totp.ValidateOpts{
	Period:    totpPeriod,
	Skew:      totpSkew,
	Digits:    otp.DigitsSix,
	Algorithm: otp.AlgorithmSHA1,
}

// totpAAD binds an encrypted TOTP secret to its user row.
func totpAAD(userID string) []byte { return []byte("user-totp:" + userID) }

// newTOTPKey generates a fresh secret. issuer is the instance name and account
// the username; both appear in the authenticator app.
func newTOTPKey(issuer, account string) (secret, url string, err error) {
	// ':' separates issuer and account in the otpauth label.
	issuer = strings.TrimSpace(strings.ReplaceAll(issuer, ":", " "))
	if issuer == "" {
		issuer = "InfraDash"
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: account,
		Period:      totpPeriod,
		SecretSize:  totpSecretSize,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return "", "", err
	}
	return key.Secret(), key.URL(), nil
}

// totpStep returns the RFC 6238 time-step counter of t.
func totpStep(t time.Time) int64 { return t.Unix() / totpPeriod }

// matchTOTP validates a 6-digit code against secret at time now, accepting the
// current step ± totpSkew. It returns the matching step so callers can reject
// replays (see replayGuard).
func matchTOTP(secret, code string, now time.Time) (int64, bool) {
	if !isDigits(code, totpDigits) {
		return 0, false
	}
	cur := totpStep(now)
	for _, delta := range []int64{0, -1, 1} {
		step := cur + delta
		want, err := totp.GenerateCodeCustom(secret, time.Unix(step*totpPeriod, 0), totpOpts)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// normalizeOTPInput removes the spaces and dashes users often type.
func normalizeOTPInput(code string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '\t' {
			return -1
		}
		return r
	}, strings.TrimSpace(code))
}

func isDigits(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
