package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"strings"
)

// Recovery codes: 10 single-use codes formatted "xxxx-xxxx-xx" over the
// lower-case base32 alphabet (50 bits each). Only their SHA-256 is stored.
const (
	recoveryCodeCount = 10
	recoveryCodeLen   = 10
	recoveryAlphabet  = "abcdefghijklmnopqrstuvwxyz234567"
)

// generateRecoveryCodes returns n display codes and their hashes.
func generateRecoveryCodes(n int) ([]string, [][]byte, error) {
	codes := make([]string, 0, n)
	hashes := make([][]byte, 0, n)
	buf := make([]byte, recoveryCodeLen)
	for len(codes) < n {
		if _, err := rand.Read(buf); err != nil {
			return nil, nil, err
		}
		raw := make([]byte, recoveryCodeLen)
		for i, b := range buf {
			// 32 divides 256, so masking keeps the distribution uniform.
			raw[i] = recoveryAlphabet[b&31]
		}
		code := formatRecoveryCode(string(raw))
		codes = append(codes, code)
		hashes = append(hashes, hashRecoveryCode(code))
	}
	return codes, hashes, nil
}

// formatRecoveryCode inserts the dashes: "abcdefghij" → "abcd-efgh-ij".
func formatRecoveryCode(raw string) string {
	return raw[:4] + "-" + raw[4:8] + "-" + raw[8:]
}

// normalizeRecoveryCode canonicalises user input (case, spaces, dashes) and
// reports whether it has the shape of a recovery code.
func normalizeRecoveryCode(in string) (string, bool) {
	raw := strings.ToLower(normalizeOTPInput(in))
	if len(raw) != recoveryCodeLen {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		if strings.IndexByte(recoveryAlphabet, raw[i]) < 0 {
			return "", false
		}
	}
	return formatRecoveryCode(raw), true
}

// hashRecoveryCode hashes a canonical code. Codes carry 50 bits of entropy and
// are single use, so a fast hash is sufficient.
func hashRecoveryCode(canonical string) []byte {
	h := sha256.Sum256([]byte(canonical))
	return h[:]
}
