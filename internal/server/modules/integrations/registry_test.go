package integrations

import (
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/internal/server/secrets"
)

func validDef(typ string) integrationsapi.TypeDef {
	return integrationsapi.TypeDef{
		Type: typ, Category: integrationsapi.CategoryDDoS, Name: "X",
		Fields: []integrationsapi.Field{{Key: "token", Label: "Token", Type: integrationsapi.FieldPassword}},
		New:    func(*integrationsapi.Instance) (integrationsapi.Runner, error) { return nopRunner{}, nil },
	}
}

func TestRegistryRejectsBrokenDefinitions(t *testing.T) {
	mutate := map[string]func(*integrationsapi.TypeDef){
		"bad type name":      func(d *integrationsapi.TypeDef) { d.Type = "Bad-Name" },
		"unknown category":   func(d *integrationsapi.TypeDef) { d.Category = "storage" },
		"no name":            func(d *integrationsapi.TypeDef) { d.Name = " " },
		"no constructor":     func(d *integrationsapi.TypeDef) { d.New = nil },
		"bad field key":      func(d *integrationsapi.TypeDef) { d.Fields[0].Key = "Token" },
		"no label":           func(d *integrationsapi.TypeDef) { d.Fields[0].Label = "" },
		"unknown field type": func(d *integrationsapi.TypeDef) { d.Fields[0].Type = "color" },
		"secret default":     func(d *integrationsapi.TypeDef) { d.Fields[0].Default = "hunter2" },
		"secret boolean": func(d *integrationsapi.TypeDef) {
			d.Fields[0].Type, d.Fields[0].Secret = integrationsapi.FieldBoolean, true
		},
		"select w/o options": func(d *integrationsapi.TypeDef) { d.Fields[0].Type = integrationsapi.FieldSelect },
		"invalid default": func(d *integrationsapi.TypeDef) {
			d.Fields[0].Type, d.Fields[0].Default = integrationsapi.FieldNumber, "abc"
		},
		"duplicate field key": func(d *integrationsapi.TypeDef) { d.Fields = append(d.Fields, d.Fields[0]) },
	}
	for name, fn := range mutate {
		t.Run(name, func(t *testing.T) {
			d := validDef("custom_type")
			d.Fields = append([]integrationsapi.Field(nil), d.Fields...)
			fn(&d)
			if _, err := newRegistry(nil, []integrationsapi.TypeDef{d}); err == nil {
				t.Fatal("broken definition accepted")
			}
		})
	}
	if _, err := newRegistry(nil, []integrationsapi.TypeDef{validDef("dup_type"), validDef("dup_type")}); err == nil {
		t.Fatal("duplicate type accepted")
	}
}

func TestRegistryDefinitions(t *testing.T) {
	env := &proxmoxEnv{rates: newRateTrackers()}
	reg, err := newRegistry([]typeEntry{proxmoxTypeEntry(env)}, []integrationsapi.TypeDef{validDef("ddos_custom")})
	if err != nil {
		t.Fatal(err)
	}
	defs := reg.defs()
	if len(defs) != 2 || defs[0].Type != "proxmox" || defs[1].Type != "ddos_custom" {
		t.Fatalf("order: %+v", defs)
	}
	// Password fields are always flagged as secret in the published definition.
	if !defs[1].Fields[0].Secret {
		t.Fatal("password field not flagged secret")
	}
	// defs returns copies.
	defs[0].Fields[0].Label = "changed"
	if reg.defs()[0].Fields[0].Label == "changed" {
		t.Fatal("registry mutated through defs()")
	}
	keys := []string{}
	for _, f := range defs[0].Fields {
		keys = append(keys, f.Key+":"+string(f.Type))
	}
	want := "base_url:url,token_id:string,token_secret:password,verify_tls:boolean,tls_fingerprint_sha256:string"
	if got := strings.Join(keys, ","); got != want {
		t.Fatalf("proxmox fields %s", got)
	}
}

func TestSecretsBoundToTheirRow(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	box, err := secrets.NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	idA, idB := "0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10", "5f0e1d2c-3b4a-4958-8776-655443322110"
	blob, err := sealSecrets(box, idA, map[string]string{"token_secret": "s3cr3t-value"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), "s3cr3t-value") {
		t.Fatal("secret stored in clear")
	}
	got, err := openSecrets(box, idA, blob)
	if err != nil || got["token_secret"] != "s3cr3t-value" {
		t.Fatalf("open own blob: %v %v", got, err)
	}
	// A blob copied to another row must not decrypt.
	if _, err := openSecrets(box, idB, blob); !errors.Is(err, errSecretsUnreadable) {
		t.Fatalf("blob of another row decrypted: %v", err)
	}
	if empty, err := sealSecrets(box, idA, map[string]string{}); err != nil || empty != nil {
		t.Fatalf("empty secrets must be stored as NULL: %v %v", empty, err)
	}
	if m, err := openSecrets(box, idA, nil); err != nil || len(m) != 0 {
		t.Fatalf("NULL blob: %v %v", m, err)
	}
}
