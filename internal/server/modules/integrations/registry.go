package integrations

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
)

var (
	typeNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)
	fieldKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// configValidator adds type-specific checks once the generic field validation
// passed (cross-field rules, formats the generic field types cannot express).
// Errors are recorded under "config.<key>" / "secrets.<key>".
type configValidator func(v *httpx.Validator, config map[string]any, secrets map[string]string)

// typeEntry is a registered integration type.
type typeEntry struct {
	def      integrationsapi.TypeDef
	validate configValidator // optional, built-in types only
}

// registry holds the integration types available on this server, in display
// order (built-in types first, then the extra types given to New).
type registry struct {
	order  []*typeEntry
	byType map[string]*typeEntry
	// available reports whether the types of a category may be used (their
	// feature module is on, see package features); nil = always.
	available func(category string) bool
}

func newRegistry(builtin []typeEntry, extra []integrationsapi.TypeDef) (*registry, error) {
	r := &registry{byType: map[string]*typeEntry{}}
	add := func(e typeEntry) error {
		def, err := normalizeTypeDef(e.def)
		if err != nil {
			return err
		}
		if _, dup := r.byType[def.Type]; dup {
			return fmt.Errorf("integrations: integration type %q is registered twice", def.Type)
		}
		entry := &typeEntry{def: def, validate: e.validate}
		r.byType[def.Type] = entry
		r.order = append(r.order, entry)
		return nil
	}
	for _, e := range builtin {
		if err := add(e); err != nil {
			return nil, err
		}
	}
	for _, def := range extra {
		if err := add(typeEntry{def: def}); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// get returns the entry of an integration type. The types of a switched-off
// module are reported missing, so they are neither offered, created, tested
// nor synced (their rows are kept, see hidden).
func (r *registry) get(typ string) (*typeEntry, bool) {
	e, ok := r.byType[typ]
	if !ok || !r.categoryAvailable(e.def.Category) {
		return nil, false
	}
	return e, true
}

// hidden reports a registered type whose module is switched off: its
// integrations disappear from the API until the module is back on.
func (r *registry) hidden(typ string) bool {
	e, ok := r.byType[typ]
	return ok && !r.categoryAvailable(e.def.Category)
}

func (r *registry) categoryAvailable(category string) bool {
	return r.available == nil || r.available(category)
}

// defs returns the type definitions in display order (copies: callers cannot
// alter the registry).
func (r *registry) defs() []integrationsapi.TypeDef {
	out := make([]integrationsapi.TypeDef, 0, len(r.order))
	for _, e := range r.order {
		if !r.categoryAvailable(e.def.Category) {
			continue
		}
		d := e.def
		d.Fields = slices.Clone(e.def.Fields)
		out = append(out, d)
	}
	return out
}

// normalizeTypeDef checks a provider's definition and returns a private copy.
// A broken definition is a programming error: New fails at start-up instead
// of producing forms the API would then reject.
func normalizeTypeDef(def integrationsapi.TypeDef) (integrationsapi.TypeDef, error) {
	fail := func(format string, args ...any) (integrationsapi.TypeDef, error) {
		return integrationsapi.TypeDef{}, fmt.Errorf("integrations: type %q: "+format, append([]any{def.Type}, args...)...)
	}
	switch {
	case !typeNamePattern.MatchString(def.Type):
		return fail("type must match %s", typeNamePattern)
	case def.Category != integrationsapi.CategoryHypervisor && def.Category != integrationsapi.CategoryDDoS:
		return fail("unknown category %q", def.Category)
	case strings.TrimSpace(def.Name) == "":
		return fail("name is required")
	case def.New == nil:
		return fail("New is required")
	}
	fields := make([]integrationsapi.Field, 0, len(def.Fields))
	seen := map[string]bool{}
	for _, f := range def.Fields {
		if err := checkFieldDef(f, seen); err != nil {
			return fail("field %q: %v", f.Key, err)
		}
		f.Options = slices.Clone(f.Options)
		// Password fields are always stored as secrets: say so in the
		// definition so generated forms send them in "secrets".
		f.Secret = isSecretField(f)
		f.CredentialTarget = isCredentialTarget(f)
		fields = append(fields, f)
	}
	def.Fields = fields
	return def, nil
}

func checkFieldDef(f integrationsapi.Field, seen map[string]bool) error {
	if !fieldKeyPattern.MatchString(f.Key) {
		return fmt.Errorf("key must match %s", fieldKeyPattern)
	}
	if seen[f.Key] {
		return fmt.Errorf("duplicate key")
	}
	seen[f.Key] = true
	if strings.TrimSpace(f.Label) == "" {
		return fmt.Errorf("label is required")
	}
	switch f.Type {
	case integrationsapi.FieldString, integrationsapi.FieldURL, integrationsapi.FieldNumber,
		integrationsapi.FieldBoolean, integrationsapi.FieldPassword, integrationsapi.FieldStringList,
		integrationsapi.FieldTextarea:
	case integrationsapi.FieldSelect:
		if len(f.Options) == 0 {
			return fmt.Errorf("select fields need options")
		}
		values := map[string]bool{}
		for _, o := range f.Options {
			if o.Value == "" || values[o.Value] {
				return fmt.Errorf("select option values must be unique and non-empty")
			}
			values[o.Value] = true
		}
	default:
		return fmt.Errorf("unknown field type %q", f.Type)
	}
	if isSecretField(f) && !secretCapable(f.Type) {
		return fmt.Errorf("secret fields must be of type string, url, password or textarea")
	}
	if isSecretField(f) && f.CredentialTarget {
		// A secret is re-entered whenever it changes: the flag would mean
		// nothing and probably hides a field declared secret by mistake.
		return fmt.Errorf("secret fields cannot be credential targets")
	}
	if f.Default != nil {
		if isSecretField(f) {
			// /integrations/types is readable by viewers: a secret default
			// would be disclosed.
			return fmt.Errorf("secret fields cannot have a default")
		}
		if _, msg := normalizeValue(f, f.Default); msg != "" {
			return fmt.Errorf("invalid default: %s", msg)
		}
	}
	return nil
}
