package inventory

import (
	"fmt"
	"strings"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

func validServer() assetFields {
	return assetFields{Kind: kindServer, Name: "srv-1", Tags: []string{}, Attributes: map[string]string{}}
}

func ptr[T any](v T) *T { return &v }

// fieldErrors runs validateAssetFields on every field and returns the
// recorded per-field messages.
func fieldErrors(f assetFields) map[string]string {
	v := httpx.NewValidator()
	validateAssetFields(v, &f, allFields)
	if err := v.Err(); err != nil {
		e, _ := httpx.AsError(err)
		return e.Details
	}
	return nil
}

func TestValidateAssetFields(t *testing.T) {
	manyAttrs := map[string]string{}
	for i := 0; i <= maxAttributes; i++ {
		manyAttrs[fmt.Sprintf("k%d", i)] = "v"
	}
	tests := []struct {
		name    string
		mutate  func(f *assetFields)
		wantErr string // field expected in error, "" = valid
	}{
		{"valid minimal server", func(*assetFields) {}, ""},
		{"unknown kind", func(f *assetFields) { f.Kind = "router" }, "kind"},
		{"empty name", func(f *assetFields) { f.Name = "" }, "name"},
		{"blank name", func(f *assetFields) { f.Name = "   " }, "name"},
		{"name 128 ok", func(f *assetFields) { f.Name = strings.Repeat("a", 128) }, ""},
		{"name 129 too long", func(f *assetFields) { f.Name = strings.Repeat("a", 129) }, "name"},
		{"name control char", func(f *assetFields) { f.Name = "a\x00b" }, "name"},
		{"server subtype ok", func(f *assetFields) { f.Subtype = "nas" }, ""},
		{"server subtype vm-only", func(f *assetFields) { f.Subtype = "lxc" }, "subtype"},
		{"vm subtype ok", func(f *assetFields) { f.Kind, f.Subtype = kindVM, "lxc" }, ""},
		{"vm subtype server-only", func(f *assetFields) { f.Kind, f.Subtype = kindVM, "dedicated" }, "subtype"},
		{"container subtype ok", func(f *assetFields) { f.Kind, f.Subtype = kindContainer, "podman" }, ""},
		{"container subtype bad", func(f *assetFields) { f.Kind, f.Subtype = kindContainer, "vps" }, "subtype"},
		{"hostname fqdn", func(f *assetFields) { f.Hostname = "web-01.example.com" }, ""},
		{"hostname underscore", func(f *assetFields) { f.Hostname = "web_01" }, "hostname"},
		{"hostname leading hyphen", func(f *assetFields) { f.Hostname = "-web" }, "hostname"},
		{"hostname too long", func(f *assetFields) { f.Hostname = strings.Repeat("a.", 127) + "ab" }, "hostname"},
		{"hostname label too long", func(f *assetFields) { f.Hostname = strings.Repeat("a", 64) }, "hostname"},
		{"negative cores", func(f *assetFields) { f.CPUCores = ptr(int64(-1)) }, "cpu_cores"},
		{"zero memory ok", func(f *assetFields) { f.MemoryBytes = ptr(int64(0)) }, ""},
		{"negative disk", func(f *assetFields) { f.DiskBytes = ptr(int64(-5)) }, "disk_bytes"},
		{"bandwidth over int32", func(f *assetFields) { f.BandwidthCapacityMbps = ptr(int64(1) << 40) }, "bandwidth_capacity_mbps"},
		{"negative cost", func(f *assetFields) { f.MonthlyCostCents = ptr(int64(-1)) }, "monthly_cost_cents"},
		{"currency ok", func(f *assetFields) { f.Currency = "EUR" }, ""},
		{"currency lower", func(f *assetFields) { f.Currency = "eur" }, "currency"},
		{"currency 4 letters", func(f *assetFields) { f.Currency = "EURO" }, "currency"},
		{"management url https", func(f *assetFields) { f.ManagementURL = "https://ipmi.example.com/" }, ""},
		{"management url ftp", func(f *assetFields) { f.ManagementURL = "ftp://ipmi.example.com/" }, "management_url"},
		{"management url javascript", func(f *assetFields) { f.ManagementURL = "javascript:alert(1)" }, "management_url"},
		{"management url credentials", func(f *assetFields) { f.ManagementURL = "https://root:pw@ipmi.example.com/" }, "management_url"},
		{"attributes ok", func(f *assetFields) { f.Attributes = map[string]string{"Rack Unit": "U12", "po.number": "42"} }, ""},
		{"attributes too many", func(f *assetFields) { f.Attributes = manyAttrs }, "attributes"},
		{"attribute key bad char", func(f *assetFields) { f.Attributes = map[string]string{"a/b": "x"} }, "attributes"},
		{"attribute key empty", func(f *assetFields) { f.Attributes = map[string]string{"": "x"} }, "attributes"},
		{"attribute key 65", func(f *assetFields) { f.Attributes = map[string]string{strings.Repeat("k", 65): "x"} }, "attributes"},
		{"attribute value too long", func(f *assetFields) { f.Attributes = map[string]string{"k": strings.Repeat("v", 1025)} }, "attributes"},
		{"attribute value control", func(f *assetFields) { f.Attributes = map[string]string{"k": "a\x01"} }, "attributes"},
		{"description multiline ok", func(f *assetFields) { f.Description = "line 1\nline 2" }, ""},
		{"os too long", func(f *assetFields) { f.OS = strings.Repeat("o", maxOSLength+1) }, "os"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := validServer()
			tt.mutate(&f)
			errs := fieldErrors(f)
			if tt.wantErr == "" {
				if errs != nil {
					t.Fatalf("unexpected errors: %v", errs)
				}
				return
			}
			if _, ok := errs[tt.wantErr]; !ok {
				t.Fatalf("expected an error on %q, got %v", tt.wantErr, errs)
			}
		})
	}
}

func TestValidateAssetFieldsOnlyChanged(t *testing.T) {
	// Discovery may have stored values the user rules reject (e.g. an
	// over-long OS string); an update touching another field must pass.
	f := validServer()
	f.OS = strings.Repeat("o", maxOSLength+10)
	v := httpx.NewValidator()
	validateAssetFields(v, &f, func(field string) bool { return field == "name" })
	if err := v.Err(); err != nil {
		t.Fatalf("unchanged invalid field was validated: %v", err)
	}
}

func TestCheckPlacement(t *testing.T) {
	tests := []struct {
		kind       string
		hasParent  bool
		parentKind string
		ok         bool
	}{
		{kindServer, false, "", true},
		{kindServer, true, kindServer, false},
		{kindVM, false, "", true}, // standalone VM (external VPS)
		{kindVM, true, kindServer, true},
		{kindVM, true, kindVM, false},
		{kindVM, true, kindContainer, false},
		{kindContainer, false, "", false},
		{kindContainer, true, kindServer, true},
		{kindContainer, true, kindVM, true},
		{kindContainer, true, kindContainer, false},
	}
	for _, tt := range tests {
		v := httpx.NewValidator()
		checkPlacement(v, tt.kind, tt.hasParent, tt.parentKind)
		if v.Valid() != tt.ok {
			t.Errorf("checkPlacement(%s, parent=%v %q) valid=%v, want %v", tt.kind, tt.hasParent, tt.parentKind, v.Valid(), tt.ok)
		}
	}
}

func TestNormalizeHostname(t *testing.T) {
	if got := normalizeHostname("  host.example.com. "); got != "host.example.com" {
		t.Fatalf("got %q", got)
	}
}
