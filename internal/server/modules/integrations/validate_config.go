package integrations

import (
	"maps"
	"sort"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

// fieldCheck is the input of validateFields.
type fieldCheck struct {
	// Config is the full non-secret configuration (PATCH replaces it).
	Config map[string]any
	// Secrets are the merged secret values (see mergeSecrets).
	Secrets map[string]string
	// SkipRequiredSecrets disables the "required" check of secrets, used when
	// the stored secrets cannot be decrypted and the request does not touch
	// them: the row stays editable (e.g. to disable it) without disclosing or
	// rewriting the unreadable blob.
	SkipRequiredSecrets bool
}

// validateFields checks config and secrets against the fields of a type and
// returns their normalized form. Errors are recorded in v under
// "config.<key>" / "secrets.<key>". Unknown keys are rejected, secret fields
// are only accepted in secrets and the others only in config; absent
// non-secret fields get their default.
func validateFields(v *httpx.Validator, e *typeEntry, in fieldCheck) (map[string]any, map[string]string) {
	fields := map[string]integrationsapi.Field{}
	for _, f := range e.def.Fields {
		fields[f.Key] = f
	}

	for _, key := range sortedKeys(in.Config) {
		f, ok := fields[key]
		switch {
		case !ok:
			v.Add("config."+key, "is not a field of this integration type")
		case isSecretField(f):
			v.Add("config."+key, "is a secret field: send it in secrets")
		}
	}
	for _, key := range sortedKeys(in.Secrets) {
		f, ok := fields[key]
		switch {
		case !ok:
			v.Add("secrets."+key, "is not a field of this integration type")
		case !isSecretField(f):
			v.Add("secrets."+key, "is not a secret field: send it in config")
		}
	}

	config := map[string]any{}
	secretsOut := map[string]string{}
	for _, f := range e.def.Fields {
		if isSecretField(f) {
			checkSecretField(v, f, in, secretsOut)
			continue
		}
		var val any
		if raw, ok := in.Config[f.Key]; ok && raw != nil {
			norm, msg := normalizeValue(f, raw)
			if msg != "" {
				v.Add("config."+f.Key, msg)
				continue
			}
			val = norm
		}
		if val == nil && f.Default != nil {
			// Defaults were validated at registration.
			val, _ = normalizeValue(f, f.Default)
		}
		if val == nil {
			if f.Required {
				v.Add("config."+f.Key, "is required")
			}
			continue
		}
		config[f.Key] = val
	}

	if v.Valid() && e.validate != nil {
		e.validate(v, config, secretsOut)
	}
	if v.Valid() && e.def.Validate != nil {
		inst := &integrationsapi.Instance{Config: config, Secrets: secretsOut}
		for _, ce := range e.def.Validate(inst) {
			prefix := "config."
			if f, ok := fields[ce.Field]; ok && isSecretField(f) {
				prefix = "secrets."
			}
			v.Add(prefix+ce.Field, ce.Message)
		}
	}
	return config, secretsOut
}

func checkSecretField(v *httpx.Validator, f integrationsapi.Field, in fieldCheck, out map[string]string) {
	raw := in.Secrets[f.Key]
	if raw == "" {
		if f.Required && !in.SkipRequiredSecrets {
			v.Add("secrets."+f.Key, "is required")
		}
		return
	}
	s, msg := normalizeSecret(f, raw)
	switch {
	case msg != "":
		v.Add("secrets."+f.Key, msg)
	case s == "":
		if f.Required && !in.SkipRequiredSecrets {
			v.Add("secrets."+f.Key, "is required")
		}
	default:
		out[f.Key] = s
	}
}

// mergeSecrets applies the PATCH semantics of secrets to the stored values:
// provided keys replace, "" clears, missing keys are kept. On create, existing
// is nil so "" simply means "not set". Stored keys that are no longer secret
// fields of the type are dropped rather than reported, since the client never
// sent them.
func mergeSecrets(e *typeEntry, existing, patch map[string]string) map[string]string {
	out := map[string]string{}
	for k, val := range existing {
		if f, ok := e.field(k); ok && isSecretField(f) && val != "" {
			out[k] = val
		}
	}
	for k, val := range patch {
		if val == "" {
			if f, ok := e.field(k); ok && isSecretField(f) {
				delete(out, k)
				continue
			}
		}
		out[k] = val
	}
	return out
}

// secretFieldsSet lists the names of the secrets that hold a value, sorted.
func secretFieldsSet(sec map[string]string) []string {
	out := make([]string, 0, len(sec))
	for k, val := range sec {
		if val != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// field returns the field of a type by key.
func (e *typeEntry) field(key string) (integrationsapi.Field, bool) {
	for _, f := range e.def.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return integrationsapi.Field{}, false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range maps.Keys(m) {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
