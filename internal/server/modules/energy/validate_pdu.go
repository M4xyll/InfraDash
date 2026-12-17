package energy

import (
	"fmt"
	"strings"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// Limits of a PDU.
const (
	defaultSNMPPort  = 161
	maxMultiplier    = 1_000_000
	minSNMPv3Secret  = 8 // RFC 3414: passwords shorter than 8 characters are refused
	maxSNMPSecretLen = 256
	maxV3Username    = 32
	maxNameLen       = 128
	maxNotesLen      = 4096
)

// pduRequest is the body of POST and PATCH /energy/pdus (PATCH: every field
// optional; POST: name, host, snmp_version and profile required).
type pduRequest struct {
	Name           *string           `json:"name"`
	LocationID     nullable[string]  `json:"location_id"`
	Host           *string           `json:"host"`
	Port           *int              `json:"port"`
	SNMPVersion    *string           `json:"snmp_version"`
	V3Username     *string           `json:"v3_username"`
	V3AuthProtocol *string           `json:"v3_auth_protocol"`
	V3PrivProtocol *string           `json:"v3_priv_protocol"`
	Profile        *string           `json:"profile"`
	OIDTemplate    *string           `json:"oid_template"`
	Multiplier     *float64          `json:"multiplier"`
	Notes          *string           `json:"notes"`
	Secrets        map[string]string `json:"secrets"`
}

// pduRow is a PDU as stored.
type pduRow struct {
	ID             string
	Name           string
	LocationID     *string
	Host           string
	Port           int
	SNMPVersion    string
	V3Username     string
	V3AuthProtocol string
	V3PrivProtocol string
	Profile        string
	OIDTemplate    string
	Multiplier     float64
	SecretsEnc     []byte
	Notes          string
}

// target is where a PDU's credentials are sent.
func (p pduRow) target() string { return fmt.Sprintf("%s:%d", p.Host, p.Port) }

// apply copies the provided fields of in onto p (normalized).
func (in *pduRequest) apply(p *pduRow) {
	if in.Name != nil {
		p.Name = strings.TrimSpace(*in.Name)
	}
	if in.LocationID.Set {
		p.LocationID = in.LocationID.Value
		if p.LocationID != nil && *p.LocationID == "" {
			p.LocationID = nil
		}
	}
	if in.Host != nil {
		p.Host = normalizeHost(*in.Host)
	}
	if in.Port != nil {
		p.Port = *in.Port
	}
	if in.SNMPVersion != nil {
		p.SNMPVersion = strings.TrimSpace(*in.SNMPVersion)
	}
	if in.V3Username != nil {
		p.V3Username = *in.V3Username
	}
	if in.V3AuthProtocol != nil {
		p.V3AuthProtocol = strings.TrimSpace(*in.V3AuthProtocol)
	}
	if in.V3PrivProtocol != nil {
		p.V3PrivProtocol = strings.TrimSpace(*in.V3PrivProtocol)
	}
	if in.Profile != nil {
		p.Profile = strings.TrimSpace(*in.Profile)
	}
	if in.OIDTemplate != nil {
		p.OIDTemplate = strings.TrimPrefix(strings.TrimSpace(*in.OIDTemplate), ".")
	}
	if in.Multiplier != nil {
		p.Multiplier = *in.Multiplier
	}
	if in.Notes != nil {
		p.Notes = strings.TrimSpace(*in.Notes)
	}
	// Fields of the other SNMP version or profile do not linger.
	if p.SNMPVersion == "v2c" {
		p.V3Username, p.V3AuthProtocol, p.V3PrivProtocol = "", "", ""
	}
	if p.Profile != "custom" {
		p.OIDTemplate = ""
	}
}

// validatePDU checks a PDU and its merged secrets.
func validatePDU(v *httpx.Validator, p *pduRow, provided, merged map[string]string) {
	v.LenBetween("name", p.Name, 1, maxNameLen)
	v.NoControlChars("name", p.Name, false)
	if p.LocationID != nil {
		v.UUID("location_id", *p.LocationID, false)
	}
	validateHost(v, "host", p.Host)
	v.IntBetween("port", p.Port, 1, 65535)
	v.OneOf("snmp_version", p.SNMPVersion, "v2c", "v3")
	v.OneOf("profile", p.Profile, profileNames...)
	if p.Profile == "custom" {
		if err := validateOIDTemplate(p.OIDTemplate); err != nil {
			v.Add("oid_template", err.Error())
		}
	}
	if !(p.Multiplier > 0 && p.Multiplier <= maxMultiplier) {
		v.Add("multiplier", fmt.Sprintf("must be above 0 and at most %d", maxMultiplier))
	}
	v.MaxLen("notes", p.Notes, maxNotesLen)

	allowed := []string{"community"}
	if p.SNMPVersion == "v3" {
		allowed = []string{"auth_password", "priv_password"}
		if p.V3Username == "" || len(p.V3Username) > maxV3Username {
			v.Add("v3_username", fmt.Sprintf("must be 1-%d characters", maxV3Username))
		}
		v.NoControlChars("v3_username", p.V3Username, false)
		v.OneOf("v3_auth_protocol", p.V3AuthProtocol, "", "sha", "sha256")
		v.OneOf("v3_priv_protocol", p.V3PrivProtocol, "", "aes")
		if p.V3PrivProtocol != "" && p.V3AuthProtocol == "" {
			v.Add("v3_priv_protocol", "requires an authentication protocol")
		}
		checkV3Secret(v, "auth_password", p.V3AuthProtocol != "", merged)
		checkV3Secret(v, "priv_password", p.V3PrivProtocol != "", merged)
	} else if c := merged["community"]; c == "" {
		v.Add("secrets.community", "is required")
	} else if len(c) > maxSNMPSecretLen {
		v.Add("secrets.community", fmt.Sprintf("must be at most %d characters", maxSNMPSecretLen))
	}
	for k := range provided {
		if !contains(allowed, k) {
			v.Add("secrets."+k, "is not a secret of this SNMP version")
		}
	}
}

// checkV3Secret requires a password of 8+ characters when its protocol is
// set, and refuses one that would be ignored.
func checkV3Secret(v *httpx.Validator, key string, needed bool, merged map[string]string) {
	val := merged[key]
	switch {
	case needed && val == "":
		v.Add("secrets."+key, "is required by the selected protocol")
	case needed && (len(val) < minSNMPv3Secret || len(val) > maxSNMPSecretLen):
		v.Add("secrets."+key, fmt.Sprintf("must be %d-%d characters", minSNMPv3Secret, maxSNMPSecretLen))
	case !needed && val != "":
		v.Add("secrets."+key, "is not used without its protocol (send \"\" to clear it)")
	}
}
