package auth

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Password length bounds (in characters).
const (
	MinPasswordLength = 12
	MaxPasswordLength = 256
)

// CheckPasswordPolicy validates a new password for the account identified by
// username and email. The returned error message is suitable as a field
// detail ("must be at least 12 characters", ...).
func CheckPasswordPolicy(password, username, email string) error {
	if !utf8.ValidString(password) {
		return errors.New("contains invalid characters")
	}
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLength {
		return fmt.Errorf("must be at least %d characters", MinPasswordLength)
	}
	if n > MaxPasswordLength {
		return fmt.Errorf("must be at most %d characters", MaxPasswordLength)
	}
	for _, r := range password {
		if unicode.IsControl(r) {
			return errors.New("contains invalid characters")
		}
	}
	lower := strings.ToLower(password)
	if (username != "" && lower == strings.ToLower(username)) ||
		(email != "" && lower == strings.ToLower(email)) {
		return errors.New("must not be your username or email address")
	}
	if isCommonPassword(lower) || isSingleCharRepeated(password) {
		return errors.New("is too common, choose a less predictable password")
	}
	return nil
}

// isSingleCharRepeated reports passwords like "aaaaaaaaaaaa".
func isSingleCharRepeated(s string) bool {
	first, _ := utf8.DecodeRuneInString(s)
	for _, r := range s {
		if r != first {
			return false
		}
	}
	return true
}
