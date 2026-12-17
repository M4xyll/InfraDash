package ipmi

import (
	"context"
	"net"
	"time"
)

// Compile-time pin of the exported API other packages are written against:
// changing a signature or a field breaks this file first.
var (
	_ func(Config) error                                                  = Config.Validate
	_ func(context.Context, Config) (*Session, error)                     = Dial
	_ func(*Session, context.Context, byte, byte, []byte) ([]byte, error) = (*Session).Command
	_ func(*Session, context.Context) error                               = (*Session).Close
	_ func(*Session) int                                                  = (*Session).CipherSuite
	_ func(context.Context, Config) (PowerReading, error)                 = GetPowerReading
	_ error                                                               = &CompletionError{}
	_                                                                     = []error{ErrTimeout, ErrAuthentication, ErrNotSupported}

	_ = Config{Address: "", Username: "", Password: "", CipherSuite: 0, Privilege: PrivilegeUser, Timeout: time.Duration(0), Retries: 0,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) { return nil, nil }}
	_ = PowerReading{Current: uint16(0), Minimum: uint16(0), Maximum: uint16(0), Average: uint16(0),
		Timestamp: time.Time{}, Period: time.Duration(0), Active: false}
	_ = CompletionError{NetFn: byte(0), Cmd: byte(0), Code: byte(0)}
)
