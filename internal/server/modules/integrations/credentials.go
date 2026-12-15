package integrations

import (
	"errors"

	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/internal/server/secrets"
)

// errSecretsUnreadable means the stored secret blob cannot be decrypted: the
// server key changed, or the blob was tampered with or copied from another
// row (the AAD binds it to its integration id).
var errSecretsUnreadable = errors.New("integrations: stored secrets cannot be decrypted")

// sealSecrets encrypts the secret values of integration id. An empty map is
// stored as NULL.
func sealSecrets(box *secrets.Box, id string, sec map[string]string) ([]byte, error) {
	if len(sec) == 0 {
		return nil, nil
	}
	return box.EncryptJSON(sec, integrationsapi.SecretAAD(id))
}

// openSecrets decrypts the secret blob of integration id (nil blob = none).
func openSecrets(box *secrets.Box, id string, blob []byte) (map[string]string, error) {
	out := map[string]string{}
	if len(blob) == 0 {
		return out, nil
	}
	if err := box.DecryptJSON(blob, integrationsapi.SecretAAD(id), &out); err != nil {
		return map[string]string{}, errSecretsUnreadable
	}
	return out, nil
}
