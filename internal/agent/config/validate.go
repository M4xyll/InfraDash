package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/M4xyll/InfraDash/internal/agent/endpoint"
	"github.com/M4xyll/InfraDash/pkg/proxmox"
)

// ErrNotEnrolled is returned by ValidateEnrolled for a config without
// credentials.
var ErrNotEnrolled = errors.New("the agent is not enrolled: run \"infradash-agent enroll --server URL\" first")

// maxNameLen bounds free-text fields copied from the enrollment answer.
const maxNameLen = 255

// Validate checks every field and returns all problems at once (errors.Join),
// so an operator can fix the file in one go. It does not require enrollment.
func (c *Config) Validate() error {
	var errs []error
	add := func(field string, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", field, err))
		}
	}

	add("server_url", c.validateServer())
	if c.TLS.FingerprintSHA256 != "" {
		_, err := endpoint.ParseFingerprint(c.TLS.FingerprintSHA256)
		add("tls.fingerprint_sha256", err)
	}
	add("agent_id / agent_token", c.validateCredentials())
	if c.AssetID != "" {
		add("asset_id", validateUUID(c.AssetID))
	}
	if len(c.AssetName) > maxNameLen {
		add("asset_name", fmt.Errorf("longer than %d characters", maxNameLen))
	}
	add("collectors.docker_socket", validateAbsPath(c.Collectors.DockerSocket))
	if _, err := ParseProxmoxMode(string(c.Collectors.Proxmox)); err != nil {
		add("collectors.proxmox", err)
	}
	add("proxmox", c.validateProxmox())
	if c.Update.CheckIntervalSeconds != 0 && (c.Update.CheckIntervalSeconds < 300 || c.Update.CheckIntervalSeconds > 604800) {
		add("update.check_interval_seconds", errors.New("must be between 300 and 604800"))
	}
	if _, err := parseLogLevel(c.LogLevel); err != nil {
		add("log_level", err)
	}
	add("state_file", validateAbsPath(c.StateFile))
	return errors.Join(errs...)
}

// ValidateEnrolled is Validate plus the requirement that the agent holds
// credentials (needed by "run").
func (c *Config) ValidateEnrolled() error {
	if err := c.Validate(); err != nil {
		return err
	}
	if !c.Enrolled() {
		return ErrNotEnrolled
	}
	return nil
}

func (c *Config) validateServer() error {
	if strings.TrimSpace(c.ServerURL) == "" {
		return errors.New("is required")
	}
	norm, err := endpoint.NormalizeServerURL(c.ServerURL, c.TLS.InsecureHTTP)
	if err != nil {
		return err
	}
	if endpoint.IsHTTP(norm) && c.TLS.FingerprintSHA256 != "" {
		return errors.New("a TLS fingerprint cannot be used with plain http://")
	}
	return nil
}

func (c *Config) validateCredentials() error {
	id, tok := strings.TrimSpace(c.AgentID), c.AgentToken
	switch {
	case id == "" && tok == "":
		return nil // not enrolled yet
	case id == "" || tok == "":
		return errors.New("both must be set (re-enroll the agent)")
	}
	if err := validateUUID(id); err != nil {
		return fmt.Errorf("agent_id %w", err)
	}
	return ValidateAgentToken(tok)
}

// validateProxmox checks the token section when it is in use.
func (c *Config) validateProxmox() error {
	mode, _ := ParseProxmoxMode(string(c.Collectors.Proxmox))
	if mode == ProxmoxOff {
		return nil
	}
	hasID, hasSecret := strings.TrimSpace(c.Proxmox.TokenID) != "", c.Proxmox.TokenSecret != ""
	if mode == ProxmoxAuto && !hasID && !hasSecret {
		return nil
	}
	if !hasID || !hasSecret {
		return errors.New("token_id and token_secret are both required when the Proxmox collector is enabled")
	}
	client, err := proxmox.New(c.ProxmoxOptions("", 0))
	if err != nil {
		return err
	}
	client.CloseIdleConnections()
	return nil
}

// ProxmoxOptions builds the pkg/proxmox client options. A pinned fingerprint
// takes precedence; otherwise the certificate is verified normally. TLS
// verification is never disabled by the agent.
func (c *Config) ProxmoxOptions(userAgent string, timeout time.Duration) proxmox.Options {
	return proxmox.Options{
		BaseURL:           strings.TrimSpace(c.Proxmox.URL),
		TokenID:           strings.TrimSpace(c.Proxmox.TokenID),
		TokenSecret:       c.Proxmox.TokenSecret,
		FingerprintSHA256: strings.TrimSpace(c.Proxmox.FingerprintSHA256),
		VerifyTLS:         strings.TrimSpace(c.Proxmox.FingerprintSHA256) == "",
		Timeout:           timeout,
		UserAgent:         userAgent,
	}
}

func validateUUID(s string) error {
	if _, err := uuid.Parse(s); err != nil || len(s) != 36 {
		return errors.New("must be a UUID")
	}
	return nil
}

func validateAbsPath(p string) error {
	if p == "" {
		return errors.New("is required")
	}
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return errors.New("must be a clean absolute path")
	}
	return nil
}

func parseLogLevel(s string) (string, error) {
	switch v := strings.ToLower(strings.TrimSpace(s)); v {
	case "debug", "info", "warn", "warning", "error":
		return v, nil
	default:
		return "", fmt.Errorf("invalid level %q (want debug, info, warn or error)", s)
	}
}
