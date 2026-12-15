package enroll

import (
	"crypto/x509"
	"errors"
	"fmt"

	"github.com/infradash/infradash/internal/agent/endpoint"
	"github.com/infradash/infradash/internal/agent/transport"
)

// ErrAlreadyEnrolled is returned when the config file already holds
// credentials and --force was not given. Installers match its text.
var ErrAlreadyEnrolled = errors.New("the agent is already enrolled (use --force to replace the existing enrollment)")

// explain wraps a server or network error with an actionable hint. The
// wrapped error keeps the HTTP status and error code (installers match
// "401", "invalid_token", "409", "conflict", "429", "426"…).
func explain(err error) error {
	var (
		rateLimited *transport.RateLimitedError
		mismatch    *endpoint.FingerprintMismatchError
		unknownCA   x509.UnknownAuthorityError
		hostname    x509.HostnameError
	)
	switch {
	case errors.Is(err, transport.ErrUnauthorized):
		return fmt.Errorf("the server rejected the enrollment token (invalid_token): it is unknown, expired, revoked or already used; "+
			"create a new one in the dashboard (Agents → Add agent): %w", err)
	case errors.Is(err, transport.ErrConflict):
		return fmt.Errorf("this asset already has an active agent (conflict): revoke it in the dashboard or use a token bound to another asset: %w", err)
	case errors.As(err, &rateLimited):
		return fmt.Errorf("too many enrollment attempts (rate_limited): wait a minute and retry: %w", err)
	case errors.Is(err, transport.ErrUnsupportedProtocol):
		return fmt.Errorf("the server does not support this agent version (unsupported_protocol): upgrade the server or use the agent it distributes: %w", err)
	case errors.As(err, &mismatch):
		return fmt.Errorf("the server certificate does not match --tls-fingerprint (it presented %s): %w", mismatch.Got, err)
	case errors.As(err, &unknownCA):
		return fmt.Errorf("the server certificate is not trusted; pin it with --tls-fingerprint (sha256) if it is self-signed: %w", err)
	case errors.As(err, &hostname):
		return fmt.Errorf("the server certificate does not match the --server host name: %w", err)
	}
	return fmt.Errorf("enrollment failed: %w", err)
}
