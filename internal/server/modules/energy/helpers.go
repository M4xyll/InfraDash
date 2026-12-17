package energy

import (
	"math"
	"net/netip"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/secrets"
)

// normalizeHost trims a host name and lower-cases it (IP literals unchanged
// in meaning).
func normalizeHost(h string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
}

// validateHost accepts an IP address or a DNS host name.
func validateHost(v *httpx.Validator, field, h string) {
	if !validHost(h) {
		v.Add(field, "must be a host name or an IP address")
	}
}

func validHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	if a, err := netip.ParseAddr(h); err == nil {
		return a.Zone() == ""
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func isUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil && len(s) == 36
}

// --- secrets ----------------------------------------------------------------

// sourceAAD and pduAAD bind encrypted secrets to their row, so a ciphertext
// copied to another row cannot be decrypted there.
func sourceAAD(assetID string) []byte { return []byte("energy_source:" + assetID) }
func pduAAD(pduID string) []byte      { return []byte("energy_pdu:" + pduID) }

// mergeSecrets applies the API's secret semantics on a copy of current:
// provided keys replace the stored value, missing keys are kept, "" clears.
// Values are not trimmed: a BMC password may legitimately end with a space.
func mergeSecrets(current, provided map[string]string) map[string]string {
	out := make(map[string]string, len(current)+len(provided))
	for k, v := range current {
		if v != "" {
			out[k] = v
		}
	}
	for k, v := range provided {
		if v == "" {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}

// secretFieldsSet lists, sorted, the keys holding a value (never nil).
func secretFieldsSet(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// seal encrypts m (nil when empty: the column stays NULL).
func seal(box *secrets.Box, aad []byte, m map[string]string) ([]byte, error) {
	if len(m) == 0 {
		return nil, nil
	}
	return box.EncryptJSON(m, aad)
}

// open decrypts stored secrets (an empty map for NULL).
func open(box *secrets.Box, aad, enc []byte) (map[string]string, error) {
	out := map[string]string{}
	if len(enc) == 0 {
		return out, nil
	}
	if err := box.DecryptJSON(enc, aad, &out); err != nil {
		return map[string]string{}, err
	}
	return out, nil
}

// checkRetarget refuses to send stored secrets to a new destination: when
// the credential target changes, every stored secret must be sent again in
// the same request (a new value, or "" to clear it). Otherwise a holder of
// energy:write could point a source at their own host and capture the BMC
// password on the next poll (IPMI and SNMPv3 leak an offline-crackable hash
// to whoever answers, Redfish and SNMPv2c the secret itself).
func checkRetarget(v *httpx.Validator, field string, stored, provided map[string]string) {
	for k, val := range stored {
		if val == "" {
			continue
		}
		if _, ok := provided[k]; !ok {
			v.Add("secrets."+k, "must be provided again when "+field+" changes")
		}
	}
}

// --- numbers ----------------------------------------------------------------

func round(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

func roundPtr(v *float64, decimals int) *float64 {
	if v == nil {
		return nil
	}
	r := round(*v, decimals)
	return &r
}

// Rounding of API values: watts to 0.1 W, energy to the Wh, money to 1/10000
// of the major unit (sub-cent amounts add up over a month).
const (
	wattsDecimals = 1
	kwhDecimals   = 3
	moneyDecimals = 4
	pctDecimals   = 2
)

// truncateError bounds a stored error message.
func truncateError(s string) string {
	const maxLen = 512
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	cut := maxLen
	for cut > 0 && !utf8RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }
