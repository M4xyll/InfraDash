package snmp

import (
	"errors"
	"fmt"
	"strings"
)

// Counters an agent puts in a Report-PDU to say why it rejected a message
// (RFC 3414 §5 usmStats*, RFC 3412 snmpInvalidMsgs..., RFC 3411/3413 contexts).
// Matched without the ".0" instance suffix, which some agents omit.
const (
	oidUnsupportedSecLevels = "1.3.6.1.6.3.15.1.1.1"
	oidNotInTimeWindows     = "1.3.6.1.6.3.15.1.1.2"
	oidUnknownUserNames     = "1.3.6.1.6.3.15.1.1.3"
	oidUnknownEngineIDs     = "1.3.6.1.6.3.15.1.1.4"
	oidWrongDigests         = "1.3.6.1.6.3.15.1.1.5"
	oidDecryptionErrors     = "1.3.6.1.6.3.15.1.1.6"
)

var reportNames = map[string]string{
	oidUnsupportedSecLevels: "usmStatsUnsupportedSecLevels",
	oidNotInTimeWindows:     "usmStatsNotInTimeWindows",
	oidUnknownUserNames:     "usmStatsUnknownUserNames",
	oidUnknownEngineIDs:     "usmStatsUnknownEngineIDs",
	oidWrongDigests:         "usmStatsWrongDigests",
	oidDecryptionErrors:     "usmStatsDecryptionErrors",
	"1.3.6.1.6.3.11.2.1.1":  "snmpUnknownSecurityModels",
	"1.3.6.1.6.3.11.2.1.2":  "snmpInvalidMsgs",
	"1.3.6.1.6.3.11.2.1.3":  "snmpUnknownPDUHandlers",
	"1.3.6.1.6.3.12.1.4":    "snmpUnavailableContexts",
	"1.3.6.1.6.3.12.1.5":    "snmpUnknownContexts",
}

// reportKind returns the base OID of the first varbind of a Report-PDU (its
// reason) and a readable name for it.
func reportKind(p *pdu) (base, name string) {
	if len(p.varbinds) == 0 {
		return "", "an empty report"
	}
	oid := p.varbinds[0].OID
	base = strings.TrimSuffix(oid, ".0")
	if n, ok := reportNames[base]; ok {
		return base, n
	}
	return base, "report " + oid
}

// reportError maps a Report-PDU received in answer to a request to an error.
// usmStatsNotInTimeWindows is handled by the caller (it triggers a resync).
func reportError(p *pdu) error {
	base, name := reportKind(p)
	switch base {
	case oidUnsupportedSecLevels, oidUnknownUserNames, oidWrongDigests, oidDecryptionErrors:
		return fmt.Errorf("%w: agent reported %s", ErrAuthentication, name)
	default:
		return fmt.Errorf("snmp: agent reported %s", name)
	}
}

// errNotInTimeWindow carries the authoritative engine's clock from an
// authenticated usmStatsNotInTimeWindows report.
type errNotInTimeWindow struct {
	boots, time int64
}

func (e *errNotInTimeWindow) Error() string {
	return "snmp: agent reported usmStatsNotInTimeWindows"
}

func isNotInTimeWindow(err error) (*errNotInTimeWindow, bool) {
	var nt *errNotInTimeWindow
	ok := errors.As(err, &nt)
	return nt, ok
}
