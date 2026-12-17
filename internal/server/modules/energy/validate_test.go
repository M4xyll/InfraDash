package energy

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// details runs fn on a fresh validator and returns its field errors.
func details(fn func(v *httpx.Validator)) map[string]string {
	v := httpx.NewValidator()
	fn(v)
	if err := v.Err(); err != nil {
		e, _ := httpx.AsError(err)
		return e.Details
	}
	return map[string]string{}
}

func TestDecodeRedfishConfig(t *testing.T) {
	var c sourceConfig
	d := details(func(v *httpx.Validator) {
		c = decodeConfig(TypeRedfish, json.RawMessage(`{"url":"https://10.0.0.5/","username":" root "}`), v)
	})
	if len(d) != 0 {
		t.Fatalf("valid config refused: %v", d)
	}
	if c.redfish.URL != "https://10.0.0.5" || c.redfish.Username != "root" || !c.redfish.VerifyTLS {
		t.Fatalf("not normalized: %+v", c.redfish)
	}
	if f, val := c.target(); f != "url" || val != "https://10.0.0.5" {
		t.Fatalf("target %s=%s", f, val)
	}

	cases := map[string]string{
		`{"url":"http://bmc","username":"root"}`:                                "config.url",
		`{"url":"https://root:pw@bmc","username":"root"}`:                       "config.url",
		`{"url":"https://bmc/redfish/v1","username":"root"}`:                    "config.url",
		`{"url":"https://bmc","username":""}`:                                   "config.username",
		`{"url":"https://bmc","username":"root","verify_tls":false}`:            "config.verify_tls",
		`{"url":"https://bmc","username":"root","tls_fingerprint_sha256":"AB"}`: "config.tls_fingerprint_sha256",
		`{"url":"https://bmc","username":"root","chassis_id":"../x"}`:           "config.chassis_id",
		`{"url":"https://bmc","username":"root","extra":1}`:                     "config",
		`{"url":42}`: "config.url",
	}
	for raw, field := range cases {
		d := details(func(v *httpx.Validator) { decodeConfig(TypeRedfish, json.RawMessage(raw), v) })
		if _, ok := d[field]; !ok {
			t.Errorf("%s: want an error on %s, got %v", raw, field, d)
		}
	}

	// Pinning allows verify_tls=false and normalizes the fingerprint.
	fp := strings.Repeat("ab", 32)
	d = details(func(v *httpx.Validator) {
		c = decodeConfig(TypeRedfish, json.RawMessage(`{"url":"https://bmc","username":"root","verify_tls":false,"tls_fingerprint_sha256":"`+fp+`"}`), v)
	})
	if len(d) != 0 || !strings.HasPrefix(c.redfish.TLSFingerprintSHA256, "AB:AB:") {
		t.Fatalf("pinned config: %v %+v", d, c.redfish)
	}
}

func TestDecodeIPMIConfig(t *testing.T) {
	var c sourceConfig
	d := details(func(v *httpx.Validator) {
		c = decodeConfig(TypeIPMI, json.RawMessage(`{"host":"BMC01.example.","username":"ADMIN"}`), v)
	})
	if len(d) != 0 || c.ipmi.Host != "bmc01.example" || c.ipmi.Port != 623 || c.ipmi.CipherSuite != 0 || c.ipmi.Privilege != "user" {
		t.Fatalf("got %v %+v", d, c.ipmi)
	}
	if _, val := c.target(); val != "bmc01.example:623" {
		t.Fatalf("target %s", val)
	}
	cases := map[string]string{
		`{"host":"bad host","username":"u"}`:                    "config.host",
		`{"host":"10.0.0.1","port":0,"username":"u"}`:           "config.port",
		`{"host":"10.0.0.1","username":"seventeen-bytes!!"}`:    "config.username",
		`{"host":"10.0.0.1","username":"u","cipher_suite":1}`:   "config.cipher_suite",
		`{"host":"10.0.0.1","username":"u","privilege":"root"}`: "config.privilege",
		`{"host":"fe80::1%eth0","username":"u"}`:                "config.host",
	}
	for raw, field := range cases {
		d := details(func(v *httpx.Validator) { decodeConfig(TypeIPMI, json.RawMessage(raw), v) })
		if _, ok := d[field]; !ok {
			t.Errorf("%s: want an error on %s, got %v", raw, field, d)
		}
	}
}

func TestDecodeManualAndPDUConfig(t *testing.T) {
	var c sourceConfig
	if d := details(func(v *httpx.Validator) { c = decodeConfig(TypeManual, json.RawMessage(`{"watts":180.5}`), v) }); len(d) != 0 || c.manual.Watts != 180.5 {
		t.Fatalf("manual: %v %+v", d, c.manual)
	}
	for _, raw := range []string{`{}`, `{"watts":0}`, `{"watts":-1}`, `{"watts":100001}`} {
		if d := details(func(v *httpx.Validator) { decodeConfig(TypeManual, json.RawMessage(raw), v) }); d["config.watts"] == "" {
			t.Errorf("manual %s accepted", raw)
		}
	}
	if d := details(func(v *httpx.Validator) { decodeConfig(TypePDU, nil, v) }); len(d) != 0 {
		t.Errorf("pdu without config refused: %v", d)
	}
	if d := details(func(v *httpx.Validator) { decodeConfig(TypePDU, json.RawMessage(`{"x":1}`), v) }); d["config"] == "" {
		t.Error("pdu config with keys accepted")
	}
}

func TestValidateOutlets(t *testing.T) {
	pdu := "0b5d3c4e-8a59-4b8e-9d55-0a0e3a5f0c11"
	if d := details(func(v *httpx.Validator) {
		validateOutlets(v, []outletRequest{{pdu, 3}, {pdu, 4}})
	}); len(d) != 0 {
		t.Fatalf("dual feed refused: %v", d)
	}
	d := details(func(v *httpx.Validator) {
		validateOutlets(v, []outletRequest{{pdu, 3}, {strings.ToUpper(pdu), 3}, {"nope", 0}})
	})
	for _, f := range []string{"outlets.1", "outlets.2.pdu_id", "outlets.2.outlet"} {
		if d[f] == "" {
			t.Errorf("missing error on %s: %v", f, d)
		}
	}
	if d := details(func(v *httpx.Validator) { validateOutlets(v, nil) }); d["outlets"] == "" {
		t.Error("empty outlet list accepted")
	}
}

func TestValidateSourceSecrets(t *testing.T) {
	d := details(func(v *httpx.Validator) {
		validateSourceSecrets(v, TypeIPMI, map[string]string{"token": "x"}, map[string]string{"password": strings.Repeat("p", 21)})
	})
	if d["secrets.token"] == "" || d["secrets.password"] == "" {
		t.Fatalf("got %v", d)
	}
	if d := details(func(v *httpx.Validator) { validateSourceSecrets(v, TypeRedfish, nil, map[string]string{}) }); d["secrets.password"] == "" {
		t.Error("redfish without password accepted")
	}
	if d := details(func(v *httpx.Validator) {
		validateSourceSecrets(v, TypeManual, map[string]string{"password": "x"}, nil)
	}); d["secrets.password"] == "" {
		t.Error("manual with a secret accepted")
	}
}

func TestCheckRetarget(t *testing.T) {
	stored := map[string]string{"password": "s3cret"}
	if d := details(func(v *httpx.Validator) { checkRetarget(v, "config.url", stored, map[string]string{}) }); d["secrets.password"] == "" {
		t.Fatal("retarget without the password accepted")
	}
	if d := details(func(v *httpx.Validator) { checkRetarget(v, "config.url", stored, map[string]string{"password": ""}) }); len(d) != 0 {
		t.Fatalf("clearing the password on retarget refused: %v", d)
	}
}

func TestMergeSecretsKeepsSpaces(t *testing.T) {
	got := mergeSecrets(map[string]string{"password": "old", "x": "y"}, map[string]string{"password": " new ", "x": ""})
	if got["password"] != " new " || len(got) != 1 {
		t.Fatalf("got %q", got)
	}
}

func TestValidatePDU(t *testing.T) {
	base := func() pduRow {
		return pduRow{Name: "PDU A", Host: "10.0.0.20", Port: 161, SNMPVersion: "v2c", Profile: "apc", Multiplier: 1}
	}
	p := base()
	if d := details(func(v *httpx.Validator) { validatePDU(v, &p, nil, map[string]string{"community": "public"}) }); len(d) != 0 {
		t.Fatalf("valid v2c refused: %v", d)
	}
	if d := details(func(v *httpx.Validator) { validatePDU(v, &p, nil, map[string]string{}) }); d["secrets.community"] == "" {
		t.Error("v2c without community accepted")
	}

	p = base()
	p.SNMPVersion, p.V3Username, p.V3AuthProtocol, p.V3PrivProtocol = "v3", "infradash", "sha256", "aes"
	ok := map[string]string{"auth_password": "authpass1", "priv_password": "privpass1"}
	if d := details(func(v *httpx.Validator) { validatePDU(v, &p, nil, ok) }); len(d) != 0 {
		t.Fatalf("valid v3 refused: %v", d)
	}
	d := details(func(v *httpx.Validator) {
		validatePDU(v, &p, map[string]string{"community": "x"}, map[string]string{"auth_password": "short"})
	})
	for _, f := range []string{"secrets.auth_password", "secrets.priv_password", "secrets.community"} {
		if d[f] == "" {
			t.Errorf("missing error on %s: %v", f, d)
		}
	}
	p.V3AuthProtocol = ""
	if d := details(func(v *httpx.Validator) { validatePDU(v, &p, nil, ok) }); d["v3_priv_protocol"] == "" || d["secrets.auth_password"] == "" {
		t.Errorf("priv without auth: %v", d)
	}

	p = base()
	p.Profile, p.OIDTemplate = "custom", "1.3.6.1.4.1.999.1.{outlet}.2"
	if d := details(func(v *httpx.Validator) { validatePDU(v, &p, nil, map[string]string{"community": "c"}) }); len(d) != 0 {
		t.Fatalf("custom refused: %v", d)
	}
}

func TestPDURequestApplyClearsOtherVersionFields(t *testing.T) {
	p := pduRow{SNMPVersion: "v3", V3Username: "u", V3AuthProtocol: "sha", Profile: "custom", OIDTemplate: "1.3.{outlet}"}
	v2c, apc := "v2c", "apc"
	(&pduRequest{SNMPVersion: &v2c, Profile: &apc}).apply(&p)
	if p.V3Username != "" || p.V3AuthProtocol != "" || p.OIDTemplate != "" {
		t.Fatalf("leftovers: %+v", p)
	}
}

func TestOIDTemplates(t *testing.T) {
	if got := outletOID("apc", "", 7); got != "1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.7" {
		t.Errorf("apc: %s", got)
	}
	if got := outletOID("raritan", "", 12); got != "1.3.6.1.4.1.13742.6.5.4.3.1.4.1.12.5" {
		t.Errorf("raritan: %s", got)
	}
	if got := outletOID("custom", "1.3.6.1.4.1.9.{outlet}.1", 3); got != "1.3.6.1.4.1.9.3.1" {
		t.Errorf("custom: %s", got)
	}
	for _, bad := range []string{"", "1.3.6", "1.3.{outlet}.{outlet}", "1.3.x.{outlet}", "3.1.{outlet}", "1.3.{outlet}x"} {
		if validateOIDTemplate(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for name, tpl := range profileOIDs {
		if err := validateOIDTemplate(tpl); err != nil {
			t.Errorf("profile %s: %v", name, err)
		}
	}
}

func TestTariffApply(t *testing.T) {
	cur, price, from := "eur", 0.2516, "2026-02-01"
	var row tariffRow
	d := details(func(v *httpx.Validator) {
		(&tariffRequest{Currency: &cur, PricePerKWh: &price, EffectiveFrom: &from}).apply(v, &row)
	})
	if len(d) != 0 || row.Currency != "EUR" || row.EffectiveFrom.Format(dateLayout) != from {
		t.Fatalf("got %v %+v", d, row)
	}
	bad := []tariffRequest{
		{Currency: ptr("euro"), PricePerKWh: &price, EffectiveFrom: &from},
		{Currency: &cur, PricePerKWh: ptr(-1.0), EffectiveFrom: &from},
		{Currency: &cur, PricePerKWh: ptr(0.1234567), EffectiveFrom: &from},
		{Currency: &cur, PricePerKWh: &price, EffectiveFrom: ptr("01/02/2026")},
		{Currency: &cur, PricePerKWh: &price},
	}
	for i, in := range bad {
		var r tariffRow
		if d := details(func(v *httpx.Validator) { in.apply(v, &r) }); len(d) == 0 {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestValidHost(t *testing.T) {
	for _, h := range []string{"bmc01", "bmc.example.com", "10.0.0.5", "fd00::5", "a-b.c"} {
		if !validHost(h) {
			t.Errorf("%q refused", h)
		}
	}
	for _, h := range []string{"", "-bmc", "bmc_01", "a..b", "fe80::1%eth0", "https://bmc", strings.Repeat("a", 64)} {
		if validHost(h) {
			t.Errorf("%q accepted", h)
		}
	}
}
