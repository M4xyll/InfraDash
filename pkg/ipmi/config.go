package ipmi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	maxUsernameLen = 16 // IPMI user name field size
	maxPasswordLen = 20 // IPMI v2.0 password (Kuid) size

	defaultTimeout = 2 * time.Second
	defaultRetries = 2
	// maxRetries bounds how many datagrams one request can fan out to, so a
	// misconfiguration cannot turn the client into a UDP packet cannon.
	maxRetries = 10
	maxTimeout = time.Minute
)

// Session privilege levels (IPMI v2.0 §6.8). DCMI Get Power Reading needs
// USER per the DCMI specification, but some BMCs ask for more.
const (
	PrivilegeUser          = 2
	PrivilegeOperator      = 3
	PrivilegeAdministrator = 4
)

// Config describes how to reach and authenticate to a BMC.
type Config struct {
	Address  string // "host:port" (port usually 623)
	Username string // ≤ 16 bytes
	Password string // ≤ 20 bytes (IPMI 2.0 key)
	// CipherSuite: 3 (RAKP-HMAC-SHA1 / HMAC-SHA1-96 / AES-CBC-128) or 17
	// (RAKP-HMAC-SHA256 / HMAC-SHA256-128 / AES-CBC-128); 0 = auto: try 17,
	// fall back to 3 when the BMC rejects the suite in the Open Session response.
	CipherSuite int
	// Privilege is the session privilege level: PrivilegeUser (also 0),
	// PrivilegeOperator or PrivilegeAdministrator. The BMC refuses a level
	// above the user's own (ErrAuthentication).
	Privilege int
	Timeout   time.Duration // per attempt; 0 → 2s
	Retries   int           // extra attempts per request after a timeout; 0 → 2; negative → none
	// Dial opens the UDP socket; nil → (&net.Dialer{}).DialContext. The caller
	// uses it to enforce a destination policy.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// Validate checks the configuration without any network access. Messages
// mention lengths only, never the credentials themselves.
func (c Config) Validate() error {
	host, port, err := net.SplitHostPort(c.Address)
	if err != nil || strings.TrimSpace(host) == "" {
		return errors.New(`ipmi: address must be "host:port"`)
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return errors.New("ipmi: address port must be between 1 and 65535")
	}
	if len(c.Username) > maxUsernameLen {
		return fmt.Errorf("ipmi: username must be at most %d bytes", maxUsernameLen)
	}
	// A NUL cannot be part of an IPMI user name: the BMC compares
	// NUL-padded fields, so it would silently truncate the name.
	if strings.IndexByte(c.Username, 0) >= 0 {
		return errors.New("ipmi: username must not contain NUL bytes")
	}
	if len(c.Password) > maxPasswordLen {
		return fmt.Errorf("ipmi: password must be at most %d bytes", maxPasswordLen)
	}
	switch c.CipherSuite {
	case 0, 3, 17:
	default:
		return errors.New("ipmi: cipher suite must be 0 (auto), 3 or 17")
	}
	switch c.Privilege {
	case 0, PrivilegeUser, PrivilegeOperator, PrivilegeAdministrator:
	default:
		return errors.New("ipmi: privilege must be 0 (user), 2 (user), 3 (operator) or 4 (administrator)")
	}
	if c.Timeout < 0 || c.Timeout > maxTimeout {
		return fmt.Errorf("ipmi: timeout must be between 0 and %s", maxTimeout)
	}
	if c.Retries > maxRetries {
		return fmt.Errorf("ipmi: retries must be at most %d", maxRetries)
	}
	return nil
}

func (c Config) privilege() byte {
	if c.Privilege == 0 {
		return privUser
	}
	return byte(c.Privilege)
}

func (c Config) timeout() time.Duration {
	if c.Timeout == 0 {
		return defaultTimeout
	}
	return c.Timeout
}

// attempts is the total number of transmissions per request.
func (c Config) attempts() int {
	switch {
	case c.Retries == 0:
		return 1 + defaultRetries
	case c.Retries < 0:
		return 1
	default:
		return 1 + c.Retries
	}
}

// suites lists the cipher suites to propose, in order.
func (c Config) suites() []*cipherSuite {
	switch c.CipherSuite {
	case 3:
		return []*cipherSuite{&suite3}
	case 17:
		return []*cipherSuite{&suite17}
	default:
		return []*cipherSuite{&suite17, &suite3}
	}
}

func (c Config) dialer() func(ctx context.Context, network, address string) (net.Conn, error) {
	if c.Dial != nil {
		return c.Dial
	}
	return (&net.Dialer{}).DialContext
}
