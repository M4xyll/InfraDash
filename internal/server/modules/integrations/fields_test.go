package integrations

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

func TestNormalizeValue(t *testing.T) {
	sel := integrationsapi.Field{Type: integrationsapi.FieldSelect, Options: []integrationsapi.Option{{Value: "ovh-eu", Label: "EU"}, {Value: "ovh-ca", Label: "CA"}}}
	f := func(typ integrationsapi.FieldType) integrationsapi.Field { return integrationsapi.Field{Type: typ} }
	cases := []struct {
		name  string
		field integrationsapi.Field
		in    any
		want  any
		bad   bool
	}{
		{"string trimmed", f(integrationsapi.FieldString), "  hello ", "hello", false},
		{"string empty is absent", f(integrationsapi.FieldString), "   ", nil, false},
		{"string not a string", f(integrationsapi.FieldString), 12.0, nil, true},
		{"string newline", f(integrationsapi.FieldString), "a\nb", nil, true},
		{"string too long", f(integrationsapi.FieldString), strings.Repeat("x", maxStringLen+1), nil, true},
		{"url ok", f(integrationsapi.FieldURL), "https://pve.example.com:8006", "https://pve.example.com:8006", false},
		{"url http ok", f(integrationsapi.FieldURL), "http://10.0.0.1/api", "http://10.0.0.1/api", false},
		{"url ftp", f(integrationsapi.FieldURL), "ftp://x.example", nil, true},
		{"url relative", f(integrationsapi.FieldURL), "/api", nil, true},
		{"url credentials", f(integrationsapi.FieldURL), "https://u:p@x.example", nil, true},
		{"number", f(integrationsapi.FieldNumber), 42.0, 42.0, false},
		{"number string", f(integrationsapi.FieldNumber), " 1.5 ", 1.5, false},
		{"number go int default", f(integrationsapi.FieldNumber), 300, 300.0, false},
		{"number NaN string", f(integrationsapi.FieldNumber), "NaN", nil, true},
		{"number Inf string", f(integrationsapi.FieldNumber), "+Inf", nil, true},
		{"number bad", f(integrationsapi.FieldNumber), "abc", nil, true},
		{"number bool", f(integrationsapi.FieldNumber), true, nil, true},
		{"bool", f(integrationsapi.FieldBoolean), false, false, false},
		{"bool string", f(integrationsapi.FieldBoolean), "TRUE", true, false},
		{"bool bad", f(integrationsapi.FieldBoolean), "yes", nil, true},
		{"bool number", f(integrationsapi.FieldBoolean), 1.0, nil, true},
		{"select ok", sel, "ovh-ca", "ovh-ca", false},
		{"select unknown", sel, "ovh-us", nil, true},
		{"select empty", sel, "", nil, false},
		{"list array", f(integrationsapi.FieldStringList), []any{" a ", "b", "a", ""}, []string{"a", "b"}, false},
		{"list string", f(integrationsapi.FieldStringList), "203.0.113.0/24\n198.51.100.0/24, 192.0.2.1", []string{"203.0.113.0/24", "198.51.100.0/24", "192.0.2.1"}, false},
		{"list empty", f(integrationsapi.FieldStringList), []any{}, nil, false},
		{"list mixed", f(integrationsapi.FieldStringList), []any{"a", 1.0}, nil, true},
		{"list too many", f(integrationsapi.FieldStringList), manyItems(maxListItems + 1), nil, true},
		{"list item too long", f(integrationsapi.FieldStringList), []any{strings.Repeat("x", maxListItemLen+1)}, nil, true},
		{"textarea multiline", f(integrationsapi.FieldTextarea), "a: 1\nb: 2\n", "a: 1\nb: 2", false},
		{"textarea control", f(integrationsapi.FieldTextarea), "a\x00", nil, true},
		{"password in config", f(integrationsapi.FieldPassword), "x", nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, msg := normalizeValue(c.field, c.in)
			if (msg != "") != c.bad {
				t.Fatalf("msg %q, bad=%v", msg, c.bad)
			}
			if !c.bad && !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %#v, want %#v", got, c.want)
			}
		})
	}
}

func manyItems(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = strings.Repeat("x", i%7+1) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)
	}
	return out
}

func TestNormalizeSecret(t *testing.T) {
	pw := integrationsapi.Field{Type: integrationsapi.FieldPassword}
	if s, msg := normalizeSecret(pw, " keep spaces "); msg != "" || s != " keep spaces " {
		t.Fatalf("password must be kept verbatim: %q %q", s, msg)
	}
	if _, msg := normalizeSecret(pw, "line\nbreak"); msg == "" {
		t.Fatal("control characters accepted in a password")
	}
	if _, msg := normalizeSecret(pw, strings.Repeat("x", maxSecretLen+1)); msg == "" {
		t.Fatal("oversized password accepted")
	}
	ta := integrationsapi.Field{Type: integrationsapi.FieldTextarea, Secret: true}
	if s, msg := normalizeSecret(ta, "Authorization: Bearer x\nX-Key: y\n"); msg != "" || s != "Authorization: Bearer x\nX-Key: y" {
		t.Fatalf("textarea secret: %q %q", s, msg)
	}
	u := integrationsapi.Field{Type: integrationsapi.FieldURL, Secret: true}
	if _, msg := normalizeSecret(u, "not a url"); msg == "" {
		t.Fatal("invalid URL secret accepted")
	}
}

// testType is a type exercising every field kind.
func testType(t *testing.T) *typeEntry {
	t.Helper()
	reg, err := newRegistry(nil, []integrationsapi.TypeDef{{
		Type: "test_all", Category: integrationsapi.CategoryDDoS, Name: "Test",
		Fields: []integrationsapi.Field{
			{Key: "url", Label: "URL", Type: integrationsapi.FieldURL, Required: true},
			{Key: "region", Label: "Region", Type: integrationsapi.FieldSelect, Default: "eu",
				Options: []integrationsapi.Option{{Value: "eu", Label: "EU"}, {Value: "us", Label: "US"}}},
			{Key: "limit", Label: "Limit", Type: integrationsapi.FieldNumber},
			{Key: "verbose", Label: "Verbose", Type: integrationsapi.FieldBoolean, Default: false},
			{Key: "blocks", Label: "Blocks", Type: integrationsapi.FieldStringList},
			{Key: "notes", Label: "Notes", Type: integrationsapi.FieldTextarea},
			{Key: "api_key", Label: "Key", Type: integrationsapi.FieldPassword, Required: true},
			{Key: "headers", Label: "Headers", Type: integrationsapi.FieldTextarea, Secret: true},
		},
		New: func(*integrationsapi.Instance) (integrationsapi.Runner, error) { return nopRunner{}, nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := reg.get("test_all")
	return e
}

type nopRunner struct{}

func (nopRunner) Test(_ context.Context) (apitypes.OKMessage, error) {
	return apitypes.OKMessage{OK: true}, nil
}
func (nopRunner) Sync(_ context.Context) (apitypes.OKMessage, error) {
	return apitypes.OKMessage{OK: true}, nil
}

func TestValidateFields(t *testing.T) {
	e := testType(t)
	v := httpx.NewValidator()
	cfg, sec := validateFields(v, e, fieldCheck{
		Config:  map[string]any{"url": "https://api.example.com", "limit": "10", "blocks": "a\nb"},
		Secrets: map[string]string{"api_key": "k-123456"},
	})
	if !v.Valid() {
		t.Fatalf("unexpected errors: %v", v.Err())
	}
	want := map[string]any{"url": "https://api.example.com", "region": "eu", "limit": 10.0, "verbose": false, "blocks": []string{"a", "b"}}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("config %#v", cfg)
	}
	if !reflect.DeepEqual(sec, map[string]string{"api_key": "k-123456"}) {
		t.Fatalf("secrets %#v", sec)
	}

	v = httpx.NewValidator()
	validateFields(v, e, fieldCheck{
		Config:  map[string]any{"unknown": 1.0, "api_key": "leak", "region": "mars", "limit": true},
		Secrets: map[string]string{"url": "https://x.example", "nope": "x"},
	})
	details := errDetails(t, v)
	for field, frag := range map[string]string{
		"config.unknown":  "not a field",
		"config.api_key":  "secret field",
		"config.region":   "one of",
		"config.limit":    "number",
		"config.url":      "required",
		"secrets.url":     "not a secret field",
		"secrets.nope":    "not a field",
		"secrets.api_key": "required",
	} {
		if !strings.Contains(details[field], frag) {
			t.Errorf("%s: got %q, want it to mention %q (all: %v)", field, details[field], frag, details)
		}
	}

	// Unreadable stored secrets: required secrets are not re-checked.
	v = httpx.NewValidator()
	validateFields(v, e, fieldCheck{Config: map[string]any{"url": "https://a.example"}, SkipRequiredSecrets: true})
	if !v.Valid() {
		t.Fatalf("skip required secrets: %v", v.Err())
	}
}

func errDetails(t *testing.T, v *httpx.Validator) map[string]string {
	t.Helper()
	apiErr, ok := httpx.AsError(v.Err())
	if !ok {
		t.Fatal("expected a validation error")
	}
	return apiErr.Details
}

func TestMergeSecrets(t *testing.T) {
	e := testType(t)
	existing := map[string]string{"api_key": "old", "headers": "A: b", "removed_field": "stale"}

	got := mergeSecrets(e, existing, map[string]string{"api_key": "new"})
	if !reflect.DeepEqual(got, map[string]string{"api_key": "new", "headers": "A: b"}) {
		t.Fatalf("replace: %v", got)
	}
	got = mergeSecrets(e, existing, map[string]string{"headers": ""})
	if !reflect.DeepEqual(got, map[string]string{"api_key": "old"}) {
		t.Fatalf("clear: %v", got)
	}
	got = mergeSecrets(e, existing, nil)
	if !reflect.DeepEqual(got, map[string]string{"api_key": "old", "headers": "A: b"}) {
		t.Fatalf("keep: %v", got)
	}
	// On create "" just means "not set".
	got = mergeSecrets(e, nil, map[string]string{"api_key": "k", "headers": ""})
	if !reflect.DeepEqual(got, map[string]string{"api_key": "k"}) {
		t.Fatalf("create: %v", got)
	}
	// Clearing a required secret fails validation.
	v := httpx.NewValidator()
	validateFields(v, e, fieldCheck{Config: map[string]any{"url": "https://a.example"},
		Secrets: mergeSecrets(e, existing, map[string]string{"api_key": ""})})
	if d := errDetails(t, v); d["secrets.api_key"] != "is required" {
		t.Fatalf("clearing a required secret: %v", d)
	}
	if got := secretFieldsSet(map[string]string{"b": "1", "a": "2", "c": ""}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("secret_fields_set %v", got)
	}
}

func TestValidateFieldsTypeHook(t *testing.T) {
	var seen *integrationsapi.Instance
	reg, err := newRegistry(nil, []integrationsapi.TypeDef{{
		Type: "test_hook", Category: integrationsapi.CategoryDDoS, Name: "Hook",
		Fields: []integrationsapi.Field{
			{Key: "path", Label: "Path", Type: integrationsapi.FieldString, Required: true},
			{Key: "token", Label: "Token", Type: integrationsapi.FieldPassword},
		},
		New: func(*integrationsapi.Instance) (integrationsapi.Runner, error) { return nopRunner{}, nil },
		Validate: func(inst *integrationsapi.Instance) []integrationsapi.ConfigError {
			seen = inst
			if inst.String("path") == "ok" {
				return nil
			}
			return []integrationsapi.ConfigError{{Field: "path", Message: "bad path"}, {Field: "token", Message: "too short"}}
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := reg.get("test_hook")

	v := httpx.NewValidator()
	validateFields(v, e, fieldCheck{Config: map[string]any{"path": " bad "}, Secrets: map[string]string{"token": "t"}})
	d := errDetails(t, v)
	if d["config.path"] != "bad path" || d["secrets.token"] != "too short" {
		t.Fatalf("hook errors are keyed by field kind: %v", d)
	}
	if seen == nil || seen.String("path") != "bad" || seen.Secret("token") != "t" {
		t.Fatalf("hook gets the normalized values: %#v", seen)
	}

	// The hook only runs once the generic validation passed.
	seen = nil
	v = httpx.NewValidator()
	validateFields(v, e, fieldCheck{Config: map[string]any{}})
	if d := errDetails(t, v); d["config.path"] != "is required" || seen != nil {
		t.Fatalf("hook ran on an invalid configuration: %v", d)
	}

	v = httpx.NewValidator()
	validateFields(v, e, fieldCheck{Config: map[string]any{"path": "ok"}})
	if !v.Valid() {
		t.Fatalf("valid configuration rejected: %v", v.Err())
	}
}
