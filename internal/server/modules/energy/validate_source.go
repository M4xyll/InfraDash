package energy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/pkg/proxmox"
)

// Limits of a source.
const (
	minPollInterval     = 10
	maxPollInterval     = 3600
	defaultPollInterval = 60
	maxManualWatts      = 100_000
	maxOutletsPerSource = 8
	maxOutletNumber     = 4096
	defaultIPMIPort     = 623
	// IPMI 2.0 limits: 16-byte user names, 20-byte passwords.
	maxIPMIUsername = 16
	maxIPMIPassword = 20
	maxPasswordLen  = 256
)

// sourceRequest is the body of PUT /energy/servers/{id}.
type sourceRequest struct {
	Type                string            `json:"type"`
	Enabled             *bool             `json:"enabled"`
	PollIntervalSeconds *int              `json:"poll_interval_seconds"`
	Config              json.RawMessage   `json:"config"`
	Secrets             map[string]string `json:"secrets"`
	Outlets             []outletRequest   `json:"outlets"`
}

// outletRequest maps a PDU outlet to the server.
type outletRequest struct {
	PDUID  string `json:"pdu_id"`
	Outlet int    `json:"outlet"`
}

// redfishConfig is the config of a "redfish" source.
type redfishConfig struct {
	URL                  string `json:"url"`
	Username             string `json:"username"`
	VerifyTLS            bool   `json:"verify_tls"`
	TLSFingerprintSHA256 string `json:"tls_fingerprint_sha256"`
	ChassisID            string `json:"chassis_id"`
}

// ipmiConfig is the config of an "ipmi" source.
type ipmiConfig struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	CipherSuite int    `json:"cipher_suite"`
	Privilege   string `json:"privilege"`
}

// ipmiPrivileges maps the session privilege names to their IPMI levels.
// DCMI only requires "user", but some BMCs refuse power readings below
// "operator" or "administrator".
var ipmiPrivileges = map[string]int{"user": 2, "operator": 3, "administrator": 4}

// manualConfig is the config of a "manual" source.
type manualConfig struct {
	Watts float64 `json:"watts"`
}

// sourceConfig is the decoded config of a source: exactly the member of its
// type is set ("pdu" sources have none, their outlets live in a table).
type sourceConfig struct {
	redfish *redfishConfig
	ipmi    *ipmiConfig
	manual  *manualConfig
}

// value returns the config as stored and returned by the API (every key
// present, defaults applied).
func (c sourceConfig) value() any {
	switch {
	case c.redfish != nil:
		return c.redfish
	case c.ipmi != nil:
		return c.ipmi
	case c.manual != nil:
		return c.manual
	}
	return struct{}{}
}

// target identifies where the credentials are sent: changing it requires the
// stored secrets to be sent again (see checkRetarget).
func (c sourceConfig) target() (field, value string) {
	switch {
	case c.redfish != nil:
		return "url", c.redfish.URL
	case c.ipmi != nil:
		return "host", fmt.Sprintf("%s:%d", c.ipmi.Host, c.ipmi.Port)
	}
	return "", ""
}

// secretKeysOf lists the secret fields a source type accepts.
func secretKeysOf(typ string) []string {
	switch typ {
	case TypeRedfish, TypeIPMI:
		return []string{"password"}
	}
	return nil
}

var chassisIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// decodeConfig decodes and validates the config of a source type. Unknown
// keys are rejected like unknown JSON fields elsewhere in the API.
func decodeConfig(typ string, raw json.RawMessage, v *httpx.Validator) sourceConfig {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		raw = json.RawMessage("{}")
	}
	switch typ {
	case TypeRedfish:
		var in struct {
			URL                  string `json:"url"`
			Username             string `json:"username"`
			VerifyTLS            *bool  `json:"verify_tls"`
			TLSFingerprintSHA256 string `json:"tls_fingerprint_sha256"`
			ChassisID            string `json:"chassis_id"`
		}
		if !strictDecode(raw, &in, v) {
			return sourceConfig{}
		}
		c := &redfishConfig{
			URL: strings.TrimRight(strings.TrimSpace(in.URL), "/"), Username: strings.TrimSpace(in.Username),
			VerifyTLS: in.VerifyTLS == nil || *in.VerifyTLS, ChassisID: strings.TrimSpace(in.ChassisID),
		}
		validateBMCURL(v, c.URL)
		v.LenBetween("config.username", c.Username, 1, 64)
		v.NoControlChars("config.username", c.Username, false)
		if fp := strings.TrimSpace(in.TLSFingerprintSHA256); fp != "" {
			if sum, err := proxmox.ParseFingerprint(fp); err != nil {
				v.Add("config.tls_fingerprint_sha256", "must be a SHA-256 fingerprint (64 hex digits, colons optional)")
			} else {
				c.TLSFingerprintSHA256 = proxmox.FormatFingerprint(sum)
			}
		}
		if !c.VerifyTLS && c.TLSFingerprintSHA256 == "" {
			v.Add("config.verify_tls", "can only be disabled when tls_fingerprint_sha256 pins the certificate")
		}
		if c.ChassisID != "" && !chassisIDRe.MatchString(c.ChassisID) {
			v.Add("config.chassis_id", "must be 1-128 letters, digits, dots, dashes or underscores")
		}
		return sourceConfig{redfish: c}
	case TypeIPMI:
		var in struct {
			Host        string `json:"host"`
			Port        *int   `json:"port"`
			Username    string `json:"username"`
			CipherSuite int    `json:"cipher_suite"`
			Privilege   string `json:"privilege"`
		}
		if !strictDecode(raw, &in, v) {
			return sourceConfig{}
		}
		c := &ipmiConfig{Host: normalizeHost(in.Host), Port: defaultIPMIPort, Username: in.Username,
			CipherSuite: in.CipherSuite, Privilege: strings.TrimSpace(in.Privilege)}
		if c.Privilege == "" {
			c.Privilege = "user"
		}
		if in.Port != nil {
			c.Port = *in.Port
		}
		validateHost(v, "config.host", c.Host)
		v.IntBetween("config.port", c.Port, 1, 65535)
		if c.Username == "" || len(c.Username) > maxIPMIUsername {
			v.Add("config.username", fmt.Sprintf("must be 1-%d bytes", maxIPMIUsername))
		}
		v.NoControlChars("config.username", c.Username, false)
		if c.CipherSuite != 0 && c.CipherSuite != 3 && c.CipherSuite != 17 {
			v.Add("config.cipher_suite", "must be 0 (automatic), 3 or 17")
		}
		if _, ok := ipmiPrivileges[c.Privilege]; !ok {
			v.Add("config.privilege", "must be user, operator or administrator")
		}
		return sourceConfig{ipmi: c}
	case TypeManual:
		var in struct {
			Watts *float64 `json:"watts"`
		}
		if !strictDecode(raw, &in, v) {
			return sourceConfig{}
		}
		if in.Watts == nil || *in.Watts <= 0 || *in.Watts > maxManualWatts {
			v.Add("config.watts", fmt.Sprintf("must be a number above 0 and at most %d", maxManualWatts))
			return sourceConfig{}
		}
		return sourceConfig{manual: &manualConfig{Watts: *in.Watts}}
	case TypePDU:
		var in struct{}
		strictDecode(raw, &in, v)
		return sourceConfig{}
	}
	return sourceConfig{}
}

// strictDecode decodes raw into dst, rejecting unknown keys and wrong types
// with a config.* validation error.
func strictDecode(raw json.RawMessage, dst any, v *httpx.Validator) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		switch {
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			v.Add("config", "has an unknown field "+strings.TrimPrefix(err.Error(), "json: unknown field "))
		case asTypeError(err, &typeErr) && typeErr.Field != "":
			v.Add("config."+typeErr.Field, "has the wrong type")
		default:
			v.Add("config", "must be an object")
		}
		return false
	}
	return true
}

func asTypeError(err error, target **json.UnmarshalTypeError) bool {
	te, ok := err.(*json.UnmarshalTypeError)
	if ok {
		*target = te
	}
	return ok
}

// validateBMCURL accepts https://host[:port] only: the password travels in
// every request (HTTP basic authentication), so plain HTTP is refused.
func validateBMCURL(v *httpx.Validator, raw string) {
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Scheme != "https" || u.Host == "" || u.Opaque != "" {
		v.Add("config.url", "must be an https:// URL of the BMC (https://host or https://host:port)")
		return
	}
	if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		v.Add("config.url", "must not contain credentials, a path or a query (https://host[:port])")
		return
	}
	validateHost(v, "config.url", normalizeHost(u.Hostname()))
}

// validateOutlets checks the outlet list of a "pdu" source (existence and
// availability of the PDUs and outlets are checked against the database).
func validateOutlets(v *httpx.Validator, outlets []outletRequest) {
	if len(outlets) == 0 || len(outlets) > maxOutletsPerSource {
		v.Add("outlets", fmt.Sprintf("must list 1 to %d PDU outlets", maxOutletsPerSource))
		return
	}
	seen := map[outletRequest]bool{}
	for i, o := range outlets {
		field := fmt.Sprintf("outlets.%d", i)
		if !isUUID(o.PDUID) {
			v.Add(field+".pdu_id", "must be a valid UUID")
		}
		if o.Outlet < 1 || o.Outlet > maxOutletNumber {
			v.Add(field+".outlet", fmt.Sprintf("must be between 1 and %d", maxOutletNumber))
		}
		key := outletRequest{PDUID: strings.ToLower(o.PDUID), Outlet: o.Outlet}
		if seen[key] {
			v.Add(field, "is listed twice")
		}
		seen[key] = true
	}
}

// validateSourceSecrets checks the merged secrets of a source.
func validateSourceSecrets(v *httpx.Validator, typ string, provided, merged map[string]string) {
	allowed := secretKeysOf(typ)
	for k := range provided {
		if !contains(allowed, k) {
			v.Add("secrets."+k, "is not a secret of this source type")
		}
	}
	switch typ {
	case TypeRedfish:
		pw := merged["password"]
		if pw == "" {
			v.Add("secrets.password", "is required")
		} else if len(pw) > maxPasswordLen {
			v.Add("secrets.password", fmt.Sprintf("must be at most %d characters", maxPasswordLen))
		}
	case TypeIPMI:
		pw := merged["password"]
		if pw == "" {
			v.Add("secrets.password", "is required")
		} else if len(pw) > maxIPMIPassword {
			v.Add("secrets.password", fmt.Sprintf("must be at most %d bytes (IPMI 2.0)", maxIPMIPassword))
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
