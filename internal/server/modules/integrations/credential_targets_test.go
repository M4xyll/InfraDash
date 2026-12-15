package integrations

import (
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

// retargetType mirrors the generic HTTP anti-DDoS type: a URL receiving an
// optional secret header block, plus a flagged non-URL destination.
func retargetType(t *testing.T) *typeEntry {
	t.Helper()
	reg, err := newRegistry(nil, []integrationsapi.TypeDef{{
		Type: "test_retarget", Category: integrationsapi.CategoryDDoS, Name: "Retarget",
		Fields: []integrationsapi.Field{
			{Key: "url", Label: "URL", Type: integrationsapi.FieldURL, Required: true},
			{Key: "region", Label: "Region", Type: integrationsapi.FieldString, CredentialTarget: true},
			{Key: "hosts", Label: "Hosts", Type: integrationsapi.FieldStringList, CredentialTarget: true},
			{Key: "path", Label: "Items path", Type: integrationsapi.FieldString},
			{Key: "headers", Label: "Headers", Type: integrationsapi.FieldTextarea, Secret: true},
			{Key: "token", Label: "Token", Type: integrationsapi.FieldPassword},
		},
		New: func(*integrationsapi.Instance) (integrationsapi.Runner, error) { return nopRunner{}, nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := reg.get("test_retarget")
	return e
}

func TestIsCredentialTarget(t *testing.T) {
	e := retargetType(t)
	want := map[string]bool{"url": true, "region": true, "hosts": true, "path": false, "headers": false, "token": false}
	for _, f := range e.def.Fields {
		if got := isCredentialTarget(f); got != want[f.Key] {
			t.Errorf("isCredentialTarget(%s) = %v", f.Key, got)
		}
		// The registry records the effective flag on its private copy.
		if f.CredentialTarget != want[f.Key] {
			t.Errorf("normalized flag of %s = %v", f.Key, f.CredentialTarget)
		}
	}
}

func TestChangedTargets(t *testing.T) {
	e := retargetType(t)
	// Stored values come back from JSON ([]any), new ones are normalized.
	stored := map[string]any{"url": "https://a.example", "hosts": []any{"h1", "h2"}, "path": "data"}
	same := map[string]any{"url": "https://a.example", "hosts": []string{"h1", "h2"}, "path": "other"}
	if got := changedTargets(e, stored, same); len(got) != 0 {
		t.Fatalf("non-target change reported: %v", got)
	}
	moved := map[string]any{"url": "https://b.example", "region": "eu", "hosts": []string{"h1", "h2"}}
	if got := strings.Join(changedTargets(e, stored, moved), ","); got != "url,region" {
		t.Fatalf("changed targets = %s", got)
	}
}

func TestCheckRetarget(t *testing.T) {
	e := retargetType(t)
	before := map[string]any{"url": "https://a.example"}
	after := map[string]any{"url": "https://attacker.example"}
	stored := map[string]string{"headers": "Authorization: Bearer x", "token": "t"}
	const msg = "must be provided again when config.url changes"

	cases := []struct {
		name string
		in   retargetCheck
		want map[string]string // nil = no error
	}{
		{"secrets kept on a retarget", retargetCheck{Before: before, After: after, Stored: stored},
			map[string]string{"secrets.headers": msg, "secrets.token": msg}},
		{"one secret sent again", retargetCheck{Before: before, After: after, Stored: stored,
			Patch: map[string]string{"token": "new"}}, map[string]string{"secrets.headers": msg}},
		{"all sent again or cleared", retargetCheck{Before: before, After: after, Stored: stored,
			Patch: map[string]string{"token": "new", "headers": ""}}, nil},
		{"no stored secret", retargetCheck{Before: before, After: after, Stored: map[string]string{}}, nil},
		{"destination unchanged", retargetCheck{Before: before, After: map[string]any{"url": "https://a.example", "path": "x"},
			Stored: stored}, nil},
		{"unreadable secrets kept", retargetCheck{Before: before, After: after, Unreadable: true},
			map[string]string{"secrets.headers": msg, "secrets.token": msg}},
		{"unreadable secrets replaced", retargetCheck{Before: before, After: after, Unreadable: true,
			Patch: map[string]string{"token": "new"}}, nil},
	}
	for _, c := range cases {
		v := httpx.NewValidator()
		checkRetarget(v, e, c.in)
		if c.want == nil {
			if !v.Valid() {
				t.Errorf("%s: unexpected errors %v", c.name, errDetails(t, v))
			}
			continue
		}
		if v.Valid() {
			t.Errorf("%s: no error", c.name)
			continue
		}
		d := errDetails(t, v)
		if len(d) != len(c.want) {
			t.Errorf("%s: errors %v, want %v", c.name, d, c.want)
		}
		for k, m := range c.want {
			if d[k] != m {
				t.Errorf("%s: %s = %q, want %q", c.name, k, d[k], m)
			}
		}
	}
}

func TestRegistryRejectsSecretCredentialTarget(t *testing.T) {
	def := validDef("bad_target")
	def.Fields[0].CredentialTarget = true
	if _, err := newRegistry(nil, []integrationsapi.TypeDef{def}); err == nil ||
		!strings.Contains(err.Error(), "credential targets") {
		t.Fatalf("secret credential target accepted: %v", err)
	}
}
