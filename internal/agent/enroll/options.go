// Package enroll implements "infradash-agent enroll": it exchanges a
// single-use enrollment token for the agent's own secret and writes the
// complete configuration file atomically (agent-protocol.md §2 and §7).
package enroll

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/endpoint"
)

// Environment variables read by the CLI (installers always use them so
// secrets never show in the process list).
const (
	EnvEnrollToken        = "INFRADASH_ENROLL_TOKEN"
	EnvProxmoxTokenSecret = "INFRADASH_PROXMOX_TOKEN_SECRET"
)

// maxNameLen bounds the requested asset name.
const maxNameLen = 255

// Options are the inputs of an enrollment.
type Options struct {
	ServerURL      string
	Token          string // ide_…, from --token or INFRADASH_ENROLL_TOKEN
	Name           string // optional asset name (defaults to the hostname server-side)
	InsecureHTTP   bool
	TLSFingerprint string

	Docker             bool
	Proxmox            config.ProxmoxMode
	ProxmoxURL         string
	ProxmoxTokenID     string
	ProxmoxTokenSecret string // only from INFRADASH_PROXMOX_TOKEN_SECRET
	ProxmoxFingerprint string

	ConfigPath string
	Force      bool // replace an existing enrolled config
}

// String never reveals the tokens.
func (o Options) String() string {
	return fmt.Sprintf("enroll.Options{server:%q name:%q token:%t proxmox:%s proxmox_token_id:%q proxmox_secret:%t config:%q force:%t}",
		o.ServerURL, o.Name, o.Token != "", o.Proxmox, o.ProxmoxTokenID, o.ProxmoxTokenSecret != "", o.ConfigPath, o.Force)
}

// buildConfig turns the options into a (not yet enrolled) configuration and
// validates everything that can be checked before contacting the server, so
// a single-use token is never consumed for a config that cannot be saved.
func buildConfig(o Options) (*config.Config, error) {
	if err := config.ValidateEnrollToken(o.Token); err != nil {
		return nil, fmt.Errorf("%w (pass --token or set %s)", err, EnvEnrollToken)
	}
	if err := validateName(o.Name); err != nil {
		return nil, err
	}
	server, err := endpoint.NormalizeServerURL(o.ServerURL, o.InsecureHTTP)
	if err != nil {
		return nil, fmt.Errorf("--server: %w", err)
	}

	cfg := config.Default()
	cfg.ServerURL = server
	cfg.TLS.InsecureHTTP = o.InsecureHTTP
	cfg.TLS.FingerprintSHA256 = strings.TrimSpace(o.TLSFingerprint)
	cfg.Collectors.Docker = o.Docker
	cfg.Collectors.Proxmox = o.Proxmox
	if cfg.Collectors.Proxmox == "" {
		cfg.Collectors.Proxmox = config.ProxmoxAuto
	}
	if u := strings.TrimSpace(o.ProxmoxURL); u != "" {
		cfg.Proxmox.URL = u
	}
	if cfg.Collectors.Proxmox != config.ProxmoxOff {
		cfg.Proxmox.TokenID = strings.TrimSpace(o.ProxmoxTokenID)
		cfg.Proxmox.TokenSecret = strings.TrimSpace(o.ProxmoxTokenSecret)
		cfg.Proxmox.FingerprintSHA256 = strings.TrimSpace(o.ProxmoxFingerprint)
		if cfg.Proxmox.TokenID != "" && cfg.Proxmox.TokenSecret == "" {
			return nil, fmt.Errorf("--proxmox-token-id is set but %s is empty", EnvProxmoxTokenSecret)
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func validateName(name string) error {
	if len(name) > maxNameLen {
		return fmt.Errorf("--name is longer than %d characters", maxNameLen)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return errors.New("--name contains control characters")
		}
	}
	return nil
}
