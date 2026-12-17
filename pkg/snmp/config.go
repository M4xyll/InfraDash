package snmp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

// Version is the SNMP protocol version spoken to the agent.
type Version int

// Supported versions. The values match the usual "-v 2c" / "-v 3" naming,
// not the on-the-wire msgVersion (1 and 3).
const (
	V2c Version = 2
	V3  Version = 3
)

// AuthProtocol is a USM authentication protocol.
type AuthProtocol string

// Supported authentication protocols.
const (
	AuthNone AuthProtocol = ""
	// AuthSHA is usmHMACSHAAuthProtocol: HMAC-SHA-1 truncated to 96 bits (RFC 3414).
	AuthSHA AuthProtocol = "sha"
	// AuthSHA256 is usmHMAC192SHA256AuthProtocol: HMAC-SHA-256 truncated to 192 bits (RFC 7860).
	AuthSHA256 AuthProtocol = "sha256"
)

// PrivProtocol is a USM privacy (encryption) protocol.
type PrivProtocol string

// Supported privacy protocols.
const (
	PrivNone PrivProtocol = ""
	// PrivAES is usmAesCfb128Protocol (RFC 3826).
	PrivAES PrivProtocol = "aes"
)

const (
	// DefaultTimeout is the per-attempt timeout used when Config.Timeout is 0.
	DefaultTimeout = 3 * time.Second
	// DefaultRetries is the number of retries used when Config.Retries is 0.
	DefaultRetries = 1
	// MaxOIDs is the maximum number of OIDs accepted by one Get.
	MaxOIDs = 64

	// RFC 3414 §11.2 recommends at least 8 octets; net-snmp refuses shorter
	// passphrases, so a shorter one could never work against it anyway.
	minPasswordLen = 8
	maxUsernameLen = 32 // SnmpAdminString (SIZE(1..32)) for usmUserName
)

// Config describes how to reach and authenticate to one SNMP agent.
//
// The zero value is not usable: Address and Version are required. Config is
// safe to print: String redacts the community and the passwords.
type Config struct {
	Address   string // "host:port"
	Version   Version
	Community string // v2c only

	// v3 (USM). The security level is derived: AuthNone → noAuthNoPriv; auth
	// without priv → authNoPriv; both → authPriv. Priv without auth is invalid.
	Username     string
	AuthProtocol AuthProtocol
	AuthPassword string
	PrivProtocol PrivProtocol
	PrivPassword string

	Timeout time.Duration // per attempt; 0 → DefaultTimeout
	Retries int           // extra attempts after a timeout; 0 → DefaultRetries; negative → no retry

	// Dial opens the UDP socket; nil → (&net.Dialer{}).DialContext. The caller
	// uses it to enforce a destination policy.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// errInvalidConfig prefixes every validation error. Messages never contain the
// community or the passwords, only which field is wrong.
var errInvalidConfig = errors.New("snmp: invalid config")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{errInvalidConfig}, args...)...)
}

// Validate checks the configuration without doing any I/O.
func (c Config) Validate() error {
	if err := validateAddress(c.Address); err != nil {
		return err
	}
	if c.Timeout < 0 {
		return invalid("negative timeout")
	}
	switch c.Version {
	case V2c:
		if c.Community == "" {
			return invalid("community is required for v2c")
		}
		return nil
	case V3:
		return c.validateUSM()
	default:
		return invalid("unsupported version %d", int(c.Version))
	}
}

func validateAddress(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return invalid("address must be host:port")
	}
	// Numeric only: a service name would trigger a lookup in /etc/services
	// and make the effective destination less obvious to the policy layer.
	p, err := strconv.ParseUint(port, 10, 16)
	if err != nil || p == 0 {
		return invalid("address port must be a number between 1 and 65535")
	}
	return nil
}

func (c Config) validateUSM() error {
	if len(c.Username) == 0 || len(c.Username) > maxUsernameLen {
		return invalid("v3 username must be 1 to %d octets", maxUsernameLen)
	}
	switch c.AuthProtocol {
	case AuthNone:
	case AuthSHA, AuthSHA256:
		if len(c.AuthPassword) < minPasswordLen {
			return invalid("auth password must be at least %d octets", minPasswordLen)
		}
	default:
		return invalid("unsupported auth protocol")
	}
	switch c.PrivProtocol {
	case PrivNone:
	case PrivAES:
		if c.AuthProtocol == AuthNone {
			return invalid("privacy requires an auth protocol")
		}
		if len(c.PrivPassword) < minPasswordLen {
			return invalid("priv password must be at least %d octets", minPasswordLen)
		}
	default:
		return invalid("unsupported priv protocol")
	}
	return nil
}

func (c Config) timeout() time.Duration {
	if c.Timeout == 0 {
		return DefaultTimeout
	}
	return c.Timeout
}

// attempts is the total number of sends per exchange (first try + retries).
func (c Config) attempts() int {
	switch {
	case c.Retries < 0:
		return 1
	case c.Retries == 0:
		return 1 + DefaultRetries
	default:
		return 1 + c.Retries
	}
}

func (c Config) dial(ctx context.Context) (net.Conn, error) {
	if c.Dial != nil {
		return c.Dial(ctx, "udp", c.Address)
	}
	return (&net.Dialer{}).DialContext(ctx, "udp", c.Address)
}

func (c Config) usesAuth() bool { return c.Version == V3 && c.AuthProtocol != AuthNone }
func (c Config) usesPriv() bool { return c.usesAuth() && c.PrivProtocol != PrivNone }

// String redacts the community and the passwords so a Config can be logged.
func (c Config) String() string {
	return fmt.Sprintf("snmp.Config{Address:%q Version:%d Community:%s Username:%q AuthProtocol:%q AuthPassword:%s PrivProtocol:%q PrivPassword:%s Timeout:%s Retries:%d}",
		c.Address, int(c.Version), redacted(c.Community), c.Username, string(c.AuthProtocol),
		redacted(c.AuthPassword), string(c.PrivProtocol), redacted(c.PrivPassword), c.Timeout, c.Retries)
}

// GoString redacts secrets for %#v as well.
func (c Config) GoString() string { return c.String() }

func redacted(s string) string {
	if s == "" {
		return `""`
	}
	return "[REDACTED]"
}
