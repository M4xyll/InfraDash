package integrations

import (
	"bytes"
	"encoding/json"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

// isCredentialTarget reports whether a field decides where the stored secrets
// are sent. Every non-secret URL field is one, whatever the provider
// declared: a provider that forgets the flag must not open a way to exfiltrate
// its credentials.
func isCredentialTarget(f integrationsapi.Field) bool {
	return !isSecretField(f) && (f.CredentialTarget || f.Type == integrationsapi.FieldURL)
}

// retargetCheck is the input of checkRetarget.
type retargetCheck struct {
	// Before is the stored configuration, After the normalized new one.
	Before, After map[string]any
	// Stored are the stored secrets (decrypted, non-empty, fields of the type).
	Stored map[string]string
	// Unreadable is set when the stored secrets cannot be decrypted: which
	// keys they hold is then unknown, but they could become readable again
	// (e.g. the previous server key is restored) and must not follow a
	// retarget either.
	Unreadable bool
	// Patch are the secrets sent with the request (nil when absent).
	Patch map[string]string
}

// changedTargets returns the credential target keys of a type whose value
// differs between two configurations, in field order.
func changedTargets(e *typeEntry, before, after map[string]any) []string {
	var out []string
	for _, f := range e.def.Fields {
		if isCredentialTarget(f) && !sameValue(before[f.Key], after[f.Key]) {
			out = append(out, f.Key)
		}
	}
	return out
}

// sameValue compares two configuration values by their JSON encoding: values
// loaded from the database ([]any, float64) and freshly normalized ones
// ([]string, float64) then compare equal when they hold the same data.
func sameValue(a, b any) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ja, jb)
}

// checkRetarget records a "secrets.<key>" error for every stored secret the
// request does not send again while it changes a credential target (sending
// "" counts: it clears the secret, which then cannot leak either). Without
// stored secrets there is nothing to protect and any change is allowed.
func checkRetarget(v *httpx.Validator, e *typeEntry, in retargetCheck) {
	changed := changedTargets(e, in.Before, in.After)
	if len(changed) == 0 {
		return
	}
	msg := "must be provided again when config." + changed[0] + " changes"
	if in.Unreadable {
		if in.Patch != nil {
			return // the request replaces the unreadable blob as a whole
		}
		for _, f := range e.def.Fields {
			if isSecretField(f) {
				v.Add("secrets."+f.Key, msg)
			}
		}
		return
	}
	for _, key := range sortedKeys(in.Stored) {
		if _, sent := in.Patch[key]; !sent {
			v.Add("secrets."+key, msg)
		}
	}
}
