package ipmi

import (
	"errors"
	"fmt"
)

var (
	// ErrTimeout means the BMC did not answer a request within the
	// configured attempts (or before the context deadline).
	ErrTimeout = errors.New("ipmi: timeout waiting for the BMC")
	// ErrAuthentication means the BMC refused the credentials (RAKP status
	// such as unauthorized name, invalid integrity check or invalid role), or
	// a RAKP 2 / RAKP 4 authentication code did not verify — most often a
	// wrong password, possibly an impostor BMC.
	ErrAuthentication = errors.New("ipmi: authentication failed")
	// ErrNotSupported means the BMC does not provide a DCMI power reading.
	ErrNotSupported = errors.New("ipmi: DCMI power reading not supported")
)

// CompletionError reports a non-zero IPMI completion code. It is returned as
// *CompletionError: use errors.As with a *CompletionError target.
type CompletionError struct {
	NetFn, Cmd, Code byte
}

func (e *CompletionError) Error() string {
	return fmt.Sprintf("ipmi: netFn 0x%02X cmd 0x%02X failed: completion code 0x%02X (%s)",
		e.NetFn, e.Cmd, e.Code, completionCodeText(e.Code))
}

// Is lets errors.Is classify a completion code by the command that produced
// it, so callers can test for ErrNotSupported / ErrAuthentication and still
// reach the exact code with errors.As.
func (e *CompletionError) Is(target error) bool {
	switch target {
	case ErrNotSupported:
		return e.NetFn == netFnDCMI && e.Cmd == cmdGetPowerReading && powerUnsupportedCode(e.Code)
	case ErrAuthentication:
		// Set Session Privilege Level: the user may not hold USER privilege.
		return e.NetFn == netFnApp && e.Cmd == cmdSetSessionPrivilege && (e.Code == 0x80 || e.Code == 0x81)
	}
	return false
}

var completionCodes = map[byte]string{
	0xC0: "node busy",
	0xC1: "invalid command",
	0xC2: "command invalid for given LUN",
	0xC3: "timeout while processing command",
	0xC4: "out of space",
	0xC5: "reservation cancelled or invalid",
	0xC6: "request data truncated",
	0xC7: "request data length invalid",
	0xC8: "request data field length limit exceeded",
	0xC9: "parameter out of range",
	0xCA: "cannot return number of requested data bytes",
	0xCB: "requested sensor, data or record not present",
	0xCC: "invalid data field in request",
	0xCD: "command illegal for specified sensor or record type",
	0xCE: "command response could not be provided",
	0xCF: "cannot execute duplicated request",
	0xD0: "SDR repository in update mode",
	0xD1: "device in firmware update mode",
	0xD2: "BMC initialization in progress",
	0xD3: "destination unavailable",
	0xD4: "insufficient privilege level",
	0xD5: "command not supported in present state",
	0xD6: "command sub-function disabled or unavailable",
	0xFF: "unspecified error",
}

func completionCodeText(code byte) string {
	if s, ok := completionCodes[code]; ok {
		return s
	}
	if code >= 0x01 && code <= 0x7E {
		return "OEM specific"
	}
	if code >= 0x80 && code <= 0xBE {
		return "command specific"
	}
	return "unknown"
}

// rmcpStatusText names the RMCP+ / RAKP status codes (IPMI v2.0 §13.24).
var rmcpStatusText = map[byte]string{
	0x01: "insufficient resources to create a session",
	0x02: "invalid session ID",
	0x03: "invalid payload type",
	0x04: "invalid authentication algorithm",
	0x05: "invalid integrity algorithm",
	0x06: "no matching authentication payload",
	0x07: "no matching integrity payload",
	0x08: "inactive session ID",
	0x09: "invalid role",
	0x0A: "unauthorized role or privilege level requested",
	0x0B: "insufficient resources to create a session at the requested role",
	0x0C: "invalid name length",
	0x0D: "unauthorized name",
	0x0E: "unauthorized GUID",
	0x0F: "invalid integrity check value",
	0x10: "invalid confidentiality algorithm",
	0x11: "no cipher suite match with proposed security algorithms",
	0x12: "illegal or unrecognized parameter",
}

func statusText(code byte) string {
	if s, ok := rmcpStatusText[code]; ok {
		return s
	}
	return "unknown status"
}

// authStatus reports RAKP status codes that mean "these credentials are not
// accepted", as opposed to resource or protocol problems.
func authStatus(code byte) bool {
	switch code {
	case 0x09, 0x0A, 0x0C, 0x0D, 0x0E, 0x0F:
		return true
	}
	return false
}

// suiteRejected reports Open Session status codes meaning "I do not do these
// algorithms", the only case where the auto mode retries with suite 3.
func suiteRejected(code byte) bool {
	switch code {
	case 0x04, 0x05, 0x06, 0x07, 0x10, 0x11:
		return true
	}
	return false
}

// rakpStatusError turns a non-zero RAKP status into an error, classifying
// credential refusals as ErrAuthentication.
func rakpStatusError(step string, code byte) error {
	if authStatus(code) {
		return fmt.Errorf("%w: %s: BMC status 0x%02X (%s)", ErrAuthentication, step, code, statusText(code))
	}
	return fmt.Errorf("ipmi: %s: BMC status 0x%02X (%s)", step, code, statusText(code))
}
