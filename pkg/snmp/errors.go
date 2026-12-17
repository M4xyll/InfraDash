package snmp

import (
	"errors"
	"fmt"
)

var (
	// ErrTimeout is returned when no matching response arrived within the
	// attempts (or before the context deadline, in which case the error also
	// matches context.DeadlineExceeded).
	ErrTimeout = errors.New("snmp: request timed out")
	// ErrAuthentication covers the USM failures an agent reports: wrong
	// digest, unknown user name, unsupported security level and decryption
	// errors. The error message names which one, never any secret.
	ErrAuthentication = errors.New("snmp: authentication failed")
)

// ResponseError is a non-zero error-status in the agent's Response-PDU.
// Get returns it as *ResponseError.
type ResponseError struct {
	Status int // error-status (RFC 3416 §3)
	Index  int // error-index: 1-based position of the faulty varbind, 0 if none
}

// statusNames are the error-status values of RFC 3416 §3.
var statusNames = [...]string{
	"noError", "tooBig", "noSuchName", "badValue", "readOnly", "genErr",
	"noAccess", "wrongType", "wrongLength", "wrongEncoding", "wrongValue",
	"noCreation", "inconsistentValue", "resourceUnavailable", "commitFailed",
	"undoFailed", "authorizationError", "notWritable", "inconsistentName",
}

func (e *ResponseError) Error() string {
	name := "unknown"
	if e.Status >= 0 && e.Status < len(statusNames) {
		name = statusNames[e.Status]
	}
	return fmt.Sprintf("snmp: agent returned error-status %s (%d) at error-index %d", name, e.Status, e.Index)
}
