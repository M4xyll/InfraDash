package integrations

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/pkg/proxmox"
)

// proxmoxTypeName is the type of the built-in agentless Proxmox integration.
const proxmoxTypeName = "proxmox"

// Proxmox configuration keys.
const (
	pveBaseURL     = "base_url"
	pveTokenID     = "token_id"
	pveTokenSecret = "token_secret"
	pveVerifyTLS   = "verify_tls"
	pveFingerprint = "tls_fingerprint_sha256"
)

// maxTokenSecretLen mirrors the limit enforced by pkg/proxmox.
const maxTokenSecretLen = 256

// proxmoxTypeEntry defines the built-in "proxmox" integration type; env
// carries what the runners need (inventory reconciliation, rate trackers).
func proxmoxTypeEntry(env *proxmoxEnv) typeEntry {
	return typeEntry{
		def: integrationsapi.TypeDef{
			Type:     proxmoxTypeName,
			Category: integrationsapi.CategoryHypervisor,
			Name:     "Proxmox VE",
			Description: "Agentless discovery of a Proxmox VE cluster or standalone node through its API: " +
				"nodes, VMs, LXC containers, storage and live guest metrics. Read-only.",
			Fields: []integrationsapi.Field{
				{
					Key: pveBaseURL, Label: "API URL", Type: integrationsapi.FieldURL, Required: true,
					Placeholder: "https://pve.example.com:8006",
					Help:        "Address of the Proxmox VE API of any node of the cluster (https).",
				},
				{
					Key: pveTokenID, Label: "API token ID", Type: integrationsapi.FieldString, Required: true,
					Placeholder: "infradash@pve!dashboard",
					Help: "Token of a dedicated read-only user (user@realm!tokenname). Grant it the PVEAuditor role only: " +
						"pveum user add infradash@pve; pveum acl modify / --users infradash@pve --roles PVEAuditor; " +
						"pveum user token add infradash@pve dashboard --privsep 0. InfraDash never changes anything on the cluster.",
				},
				{
					Key: pveTokenSecret, Label: "API token secret", Type: integrationsapi.FieldPassword,
					Required: true, Secret: true,
					Help: "The secret (UUID) shown once by Proxmox when the token is created. Stored encrypted.",
				},
				{
					Key: pveVerifyTLS, Label: "Verify TLS certificate", Type: integrationsapi.FieldBoolean, Default: true,
					Help: "Check the certificate against the system trust store. Can only be turned off when a " +
						"certificate fingerprint is pinned below.",
				},
				{
					Key: pveFingerprint, Label: "Pinned certificate fingerprint (SHA-256)", Type: integrationsapi.FieldString,
					Placeholder: "AB:CD:EF:…",
					Help: "Pin the certificate for self-signed setups (the Proxmox default): only a certificate with this " +
						"SHA-256 fingerprint is accepted, and certificate verification is then not needed. Shown in the " +
						"Proxmox GUI (node > System > Certificates) or by: openssl x509 -noout -fingerprint -sha256 " +
						"-in /etc/pve/local/pve-ssl.pem",
				},
			},
			SupportsSync: true,
			New: func(inst *integrationsapi.Instance) (integrationsapi.Runner, error) {
				return newProxmoxRunner(env, inst)
			},
		},
		validate: validateProxmoxConfig,
	}
}

// proxmoxOptions maps an integration configuration to client options. A
// pinned fingerprint takes precedence over verify_tls (pkg/proxmox ignores
// VerifyTLS when a pin is set); insecure mode is never used.
func proxmoxOptions(config map[string]any, sec map[string]string) proxmox.Options {
	inst := &integrationsapi.Instance{Config: config, Secrets: sec}
	return proxmox.Options{
		BaseURL:           inst.String(pveBaseURL),
		TokenID:           inst.String(pveTokenID),
		TokenSecret:       inst.Secret(pveTokenSecret),
		VerifyTLS:         inst.Bool(pveVerifyTLS, true),
		FingerprintSHA256: strings.TrimSpace(inst.String(pveFingerprint)),
	}
}

// validateProxmoxConfig adds the Proxmox-specific rules to the generic field
// validation (which already enforced presence and types).
func validateProxmoxConfig(v *httpx.Validator, config map[string]any, sec map[string]string) {
	opts := proxmoxOptions(config, sec)
	if msg := checkProxmoxURL(opts.BaseURL); msg != "" {
		v.Add("config."+pveBaseURL, msg)
	}
	if proxmox.ValidateTokenID(opts.TokenID) != nil {
		v.Add("config."+pveTokenID, "must have the form user@realm!tokenname")
	}
	if opts.FingerprintSHA256 != "" {
		if _, err := proxmox.ParseFingerprint(opts.FingerprintSHA256); err != nil {
			v.Add("config."+pveFingerprint, "must be a SHA-256 fingerprint (64 hex digits, colons optional)")
		}
	} else if !opts.VerifyTLS {
		v.Add("config."+pveVerifyTLS, "can only be disabled when a certificate fingerprint is pinned")
	}
	if s, ok := sec[pveTokenSecret]; ok {
		if msg := checkTokenSecret(s); msg != "" {
			v.Add("secrets."+pveTokenSecret, msg)
		}
	}
	if !v.Valid() || opts.TokenSecret == "" {
		return
	}
	// Last line of defence: the client's own validation (no request is sent).
	if _, err := proxmox.New(opts); err != nil {
		v.Add("config", strings.TrimPrefix(err.Error(), proxmox.ErrInvalidOptions.Error()+": "))
	}
}

// checkProxmoxURL requires https (plain http only towards loopback, like
// pkg/proxmox) and no query, fragment or credentials.
func checkProxmoxURL(raw string) string {
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Host == "":
		return "must be an absolute https URL"
	case u.User != nil:
		return "must not contain credentials"
	case u.RawQuery != "" || u.Fragment != "":
		return "must not contain a query or fragment"
	case u.Scheme == "http" && !isLoopbackHost(u.Hostname()):
		return "must use https (plain http is only allowed towards localhost)"
	case u.Scheme != "https" && u.Scheme != "http":
		return "must be an absolute https URL"
	}
	return ""
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// checkTokenSecret mirrors pkg/proxmox: printable ASCII without spaces (the
// secret goes into an HTTP header), at most 256 characters.
func checkTokenSecret(s string) string {
	if len(s) > maxTokenSecretLen {
		return fmt.Sprintf("must be at most %d characters", maxTokenSecretLen)
	}
	for _, r := range s {
		if r <= ' ' || r > '~' {
			return "must not contain spaces or non-ASCII characters"
		}
	}
	return ""
}

// proxmoxRunner runs one configured Proxmox integration.
type proxmoxRunner struct {
	env    *proxmoxEnv
	inst   *integrationsapi.Instance
	client *proxmox.Client
}

func newProxmoxRunner(env *proxmoxEnv, inst *integrationsapi.Instance) (integrationsapi.Runner, error) {
	client, err := proxmox.New(proxmoxOptions(inst.Config, inst.Secrets))
	if err != nil {
		// pkg/proxmox never puts the secret in its errors.
		return nil, &publicError{msg: "Invalid configuration: " +
			strings.TrimPrefix(err.Error(), proxmox.ErrInvalidOptions.Error()+": "), cause: err}
	}
	return &proxmoxRunner{env: env, inst: inst, client: client}, nil
}

// Test checks connectivity, TLS and the token with two cheap read calls.
func (r *proxmoxRunner) Test(ctx context.Context) (apitypes.OKMessage, error) {
	ver, err := r.client.Version(ctx)
	if err != nil {
		return apitypes.OKMessage{}, explainProxmoxError(err)
	}
	cluster, err := r.client.ClusterName(ctx)
	if err != nil {
		return apitypes.OKMessage{}, explainProxmoxError(err)
	}
	msg := fmt.Sprintf("Connected to Proxmox VE %s (standalone node)", ver.Version)
	if cluster != "" {
		msg = fmt.Sprintf("Connected to Proxmox VE %s, cluster %q", ver.Version, cluster)
	}
	return apitypes.OKMessage{OK: true, Message: msg, Details: map[string]any{
		"version": ver.Version, "cluster": cluster, "standalone": cluster == "",
	}}, nil
}

// explainProxmoxError adds a hint to the errors users can fix themselves.
// Messages of pkg/proxmox are already redacted.
func explainProxmoxError(err error) error {
	var mismatch *proxmox.FingerprintMismatchError
	switch {
	case errors.As(err, &mismatch):
		return &publicError{msg: err.Error() + " (check the pinned fingerprint)", cause: err}
	case proxmox.IsAuthError(err):
		return &publicError{msg: err.Error() + " (check the token ID/secret and that the token has the PVEAuditor role)", cause: err}
	}
	return err
}
