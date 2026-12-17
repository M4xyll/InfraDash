package energy

import (
	"fmt"
	"strconv"
	"strings"
)

// PDU profiles: the OID of the active power (watts) of one outlet, with the
// outlet number in place of "{outlet}". They target the common metered-by-
// outlet PDU families; anything else is read with the "custom" profile. The
// test endpoint shows the value read, so a wrong profile is visible at once.
const outletPlaceholder = "{outlet}"

var profileOIDs = map[string]string{
	// APC Switched/Metered-by-Outlet Rack PDU (AP86xx, AP88xx), PowerNet-MIB
	// rPDU2OutletMeteredStatusPower, watts, indexed by outlet on a single PDU.
	"apc": "1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.{outlet}",
	// Raritan PX2/PX3, PDU2-MIB measurementsOutletSensorValue of PDU 1,
	// sensor type activePower (5), watts (0 decimal digits).
	"raritan": "1.3.6.1.4.1.13742.6.5.4.3.1.4.1.{outlet}.5",
	// Eaton ePDU (G3, managed and metered-by-outlet), EATON-EPDU-MIB
	// outletWatts of the master unit (strapping index 0), watts.
	"eaton": "1.3.6.1.4.1.534.6.6.7.6.5.1.3.0.{outlet}",
}

// Profiles lists the accepted profile names.
var profileNames = []string{"apc", "raritan", "eaton", "custom"}

// outletOID returns the OID to read for an outlet.
func outletOID(profile, template string, outlet int) string {
	t := template
	if profile != "custom" {
		t = profileOIDs[profile]
	}
	return strings.Replace(t, outletPlaceholder, strconv.Itoa(outlet), 1)
}

// validateOIDTemplate checks a custom template: a numeric OID with exactly
// one "{outlet}" placeholder standing for a whole sub-identifier.
func validateOIDTemplate(t string) error {
	t = strings.TrimPrefix(strings.TrimSpace(t), ".")
	if strings.Count(t, outletPlaceholder) != 1 {
		return fmt.Errorf("must contain {outlet} exactly once")
	}
	if len(t) > 256 {
		return fmt.Errorf("must be at most 256 characters")
	}
	parts := strings.Split(t, ".")
	if len(parts) < 3 {
		return fmt.Errorf("must be a numeric OID such as 1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.{outlet}")
	}
	for _, p := range parts {
		if p == outletPlaceholder {
			continue
		}
		if p == "" || len(p) > 10 {
			return fmt.Errorf("must be a numeric OID such as 1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.{outlet}")
		}
		if _, err := strconv.ParseUint(p, 10, 32); err != nil {
			return fmt.Errorf("must be a numeric OID such as 1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.{outlet}")
		}
	}
	if parts[0] != "0" && parts[0] != "1" && parts[0] != "2" {
		return fmt.Errorf("must start with 0, 1 or 2")
	}
	return nil
}
