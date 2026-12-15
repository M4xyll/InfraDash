package config

import (
	"fmt"
	"strings"

	"github.com/infradash/infradash/pkg/protocol"
)

// tokenBodyLength is the number of base62 characters after a token prefix
// (pkg/protocol: "<prefix>" + 40 base62 characters).
const tokenBodyLength = 40

// ValidateEnrollToken checks the "ide_" + 40 base62 format of an enrollment
// token. The message never echoes the token.
func ValidateEnrollToken(tok string) error {
	return validateToken(tok, protocol.EnrollmentTokenPrefix, "enrollment token")
}

// ValidateAgentToken checks the "ida_" + 40 base62 format of an agent secret.
// Strict validation also guarantees the value is safe in an HTTP header.
func ValidateAgentToken(tok string) error {
	return validateToken(tok, protocol.AgentTokenPrefix, "agent token")
}

func validateToken(tok, prefix, what string) error {
	if tok == "" {
		return fmt.Errorf("%s is required", what)
	}
	body, ok := strings.CutPrefix(tok, prefix)
	if !ok {
		return fmt.Errorf("%s must start with %q", what, prefix)
	}
	if len(body) != tokenBodyLength {
		return fmt.Errorf("%s must be %q followed by %d letters and digits", what, prefix, tokenBodyLength)
	}
	for i := 0; i < len(body); i++ {
		if !isBase62(body[i]) {
			return fmt.Errorf("%s contains invalid characters", what)
		}
	}
	return nil
}

func isBase62(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
