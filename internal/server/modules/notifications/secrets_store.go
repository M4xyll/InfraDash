package notifications

import (
	"sort"
	"strings"

	"github.com/infradash/infradash/internal/server/secrets"
)

// secretAAD binds a channel's encrypted secrets to its row, so a ciphertext
// copied into another channel cannot be decrypted there.
func secretAAD(channelID string) []byte { return []byte("notification:" + channelID) }

// mergeSecrets applies PATCH semantics on a copy of current: provided keys are
// replaced (trimmed), missing keys kept, "" clears. The result never holds
// empty values.
func mergeSecrets(current, provided map[string]string) map[string]string {
	out := make(map[string]string, len(current)+len(provided))
	for k, v := range current {
		if v != "" {
			out[k] = v
		}
	}
	for k, v := range provided {
		if v = strings.TrimSpace(v); v == "" {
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

// changedSecretKeys lists, sorted, the keys whose value differs between a and
// b (for audit metadata: names only, never values).
func changedSecretKeys(a, b map[string]string) []string {
	out := []string{}
	for k, v := range a {
		if b[k] != v {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// sealSecrets encrypts m for channelID (nil when empty: secret_enc NULL).
func sealSecrets(box *secrets.Box, channelID string, m map[string]string) ([]byte, error) {
	if len(m) == 0 {
		return nil, nil
	}
	return box.EncryptJSON(m, secretAAD(channelID))
}

// openSecrets decrypts a channel's secrets (empty map when none are stored).
func openSecrets(box *secrets.Box, channelID string, enc []byte) (map[string]string, error) {
	out := map[string]string{}
	if len(enc) == 0 {
		return out, nil
	}
	if err := box.DecryptJSON(enc, secretAAD(channelID), &out); err != nil {
		return map[string]string{}, err
	}
	return out, nil
}
