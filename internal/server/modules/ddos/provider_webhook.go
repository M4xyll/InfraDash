package ddos

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

const (
	webhookSecretKey = "signing_secret"
	// minWebhookSecretLen is enforced when the integration is saved; a
	// shorter secret stored earlier still verifies requests (Test flags it)
	// so a weak setup degrades instead of breaking.
	minWebhookSecretLen = 16
)

func (m *Module) webhookTypeDef() integrationsapi.TypeDef {
	return integrationsapi.TypeDef{
		Type:     TypeWebhook,
		Category: integrationsapi.CategoryDDoS,
		Name:     "Anti-DDoS webhook",
		Description: "Receive attack notifications pushed by any system. Requests are POSTed to the " +
			"webhook URL with X-InfraDash-Timestamp (unix seconds) and X-InfraDash-Signature: " +
			"sha256=<hex HMAC-SHA256(signing secret, timestamp + \".\" + body)>.",
		Fields: []integrationsapi.Field{{
			Key: webhookSecretKey, Label: "Signing secret", Type: integrationsapi.FieldPassword,
			Required: true, Secret: true,
			Help: "Shared secret used to sign each request (at least 16 random characters).",
		}},
		SupportsSync:    false,
		SupportsWebhook: true,
		New: func(inst *integrationsapi.Instance) (integrationsapi.Runner, error) {
			return &webhookRunner{secret: inst.Secret(webhookSecretKey)}, nil
		},
		Validate: validateWebhookConfig,
	}
}

// webhookRunner only validates the configuration: data arrives through the
// inbound endpoint.
type webhookRunner struct {
	secret string
}

func (r *webhookRunner) Test(context.Context) (apitypes.OKMessage, error) {
	switch n := utf8.RuneCountInString(r.secret); {
	case n == 0:
		return apitypes.OKMessage{OK: false, Message: "The signing secret is not set"}, nil
	case n < minWebhookSecretLen:
		return apitypes.OKMessage{OK: false, Message: "The signing secret is too short: use at least 16 random characters"}, nil
	}
	return apitypes.OKMessage{OK: true, Message: "Ready to receive signed webhook requests"}, nil
}

func (r *webhookRunner) Sync(context.Context) (apitypes.OKMessage, error) {
	return apitypes.OKMessage{}, errors.New("webhook integrations receive data, they cannot be synchronised")
}
