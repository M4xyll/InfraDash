// Package config loads, validates and atomically saves the agent configuration
// file (/etc/infradash-agent/agent.yaml, agent-protocol.md §7). The file holds
// secrets (agent token, Proxmox token secret): it is written with mode 0600 and
// its String/LogValue forms never reveal them.
package config

import (
	"fmt"
	"log/slog"
	"strings"
)

// Well-known paths and defaults (agent-protocol.md §7).
const (
	DefaultPath         = "/etc/infradash-agent/agent.yaml"
	DefaultStateFile    = "/var/lib/infradash-agent/state.json"
	DefaultDockerSocket = "/var/run/docker.sock"
	DefaultProxmoxURL   = "https://127.0.0.1:8006"
	DefaultLogLevel     = "info"
)

// Config is the content of agent.yaml.
type Config struct {
	ServerURL  string `yaml:"server_url"`
	AgentID    string `yaml:"agent_id"`
	AgentToken string `yaml:"agent_token"` // secret
	// AssetID and AssetName are informational copies of the enrollment answer,
	// used by "status" (dashboard link) and never sent back to the server.
	AssetID    string           `yaml:"asset_id,omitempty"`
	AssetName  string           `yaml:"asset_name,omitempty"`
	TLS        TLSConfig        `yaml:"tls"`
	Collectors CollectorsConfig `yaml:"collectors"`
	Proxmox    ProxmoxConfig    `yaml:"proxmox"`
	Update     UpdateConfig     `yaml:"update"`
	LogLevel   string           `yaml:"log_level"`
	StateFile  string           `yaml:"state_file"`
}

// UpdateConfig controls the agent self-update (binary swapped in place, the
// service manager restarts into the new build).
type UpdateConfig struct {
	// Enabled turns on the periodic self-update (off by default: an update
	// replaces the binary without operator consent).
	Enabled bool `yaml:"enabled"`
	// CheckIntervalSeconds is the time between update checks; 0 uses the
	// default (6 h). 300..604800 when set.
	CheckIntervalSeconds int `yaml:"check_interval_seconds"`
}

// DefaultCheckIntervalSeconds is applied when CheckIntervalSeconds is 0.
const DefaultCheckIntervalSeconds = 6 * 60 * 60

// TLSConfig controls how the agent authenticates the server.
type TLSConfig struct {
	// FingerprintSHA256 optionally pins the server leaf certificate (hex, colons optional).
	FingerprintSHA256 string `yaml:"fingerprint_sha256"`
	// InsecureHTTP must be true to allow an http:// server_url.
	InsecureHTTP bool `yaml:"insecure_http"`
}

// CollectorsConfig enables the optional collectors. The server can further
// disable them (AgentConfig) but never enable one disabled here.
type CollectorsConfig struct {
	Docker       bool        `yaml:"docker"`
	DockerSocket string      `yaml:"docker_socket"`
	Proxmox      ProxmoxMode `yaml:"proxmox"`
}

// ProxmoxConfig is the read-only API token used against the local node.
type ProxmoxConfig struct {
	URL               string `yaml:"url"`
	TokenID           string `yaml:"token_id"`
	TokenSecret       string `yaml:"token_secret"` // secret
	FingerprintSHA256 string `yaml:"fingerprint_sha256"`
}

// Default returns a configuration with every default applied and no
// enrollment.
func Default() *Config {
	return &Config{
		Collectors: CollectorsConfig{
			Docker:       true,
			DockerSocket: DefaultDockerSocket,
			Proxmox:      ProxmoxAuto,
		},
		Proxmox:   ProxmoxConfig{URL: DefaultProxmoxURL},
		LogLevel:  DefaultLogLevel,
		StateFile: DefaultStateFile,
	}
}

// applyDefaults fills fields left empty by a partial file.
func (c *Config) applyDefaults() {
	if strings.TrimSpace(c.Collectors.DockerSocket) == "" {
		c.Collectors.DockerSocket = DefaultDockerSocket
	}
	if c.Collectors.Proxmox == "" {
		c.Collectors.Proxmox = ProxmoxAuto
	}
	if strings.TrimSpace(c.Proxmox.URL) == "" {
		c.Proxmox.URL = DefaultProxmoxURL
	}
	if strings.TrimSpace(c.LogLevel) == "" {
		c.LogLevel = DefaultLogLevel
	}
	if strings.TrimSpace(c.StateFile) == "" {
		c.StateFile = DefaultStateFile
	}
}

// Enrolled reports whether the configuration carries agent credentials.
func (c *Config) Enrolled() bool {
	return strings.TrimSpace(c.AgentID) != "" && strings.TrimSpace(c.AgentToken) != ""
}

// ProxmoxTokenConfigured reports whether a Proxmox API token is present.
func (c *Config) ProxmoxTokenConfigured() bool {
	return strings.TrimSpace(c.Proxmox.TokenID) != "" && c.Proxmox.TokenSecret != ""
}

// SlogLevel converts LogLevel (validated) to a slog level.
func (c *Config) SlogLevel() slog.Level {
	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// String describes the configuration without secrets.
func (c *Config) String() string {
	return fmt.Sprintf("config{server_url:%q agent_id:%q agent_token:%s tls_pinned:%t insecure_http:%t docker:%t proxmox:%s proxmox_token_id:%q proxmox_token_secret:%s}",
		c.ServerURL, c.AgentID, redacted(c.AgentToken), c.TLS.FingerprintSHA256 != "", c.TLS.InsecureHTTP,
		c.Collectors.Docker, c.Collectors.Proxmox, c.Proxmox.TokenID, redacted(c.Proxmox.TokenSecret))
}

// GoString redacts secrets for %#v.
func (c *Config) GoString() string { return c.String() }

// LogValue implements slog.LogValuer without secrets.
func (c *Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("server_url", c.ServerURL),
		slog.String("agent_id", c.AgentID),
		slog.String("agent_token", redacted(c.AgentToken)),
		slog.Bool("tls_pinned", c.TLS.FingerprintSHA256 != ""),
		slog.Bool("insecure_http", c.TLS.InsecureHTTP),
		slog.Bool("docker", c.Collectors.Docker),
		slog.String("proxmox", string(c.Collectors.Proxmox)),
		slog.String("proxmox_token_id", c.Proxmox.TokenID),
		slog.String("proxmox_token_secret", redacted(c.Proxmox.TokenSecret)),
	)
}

// redacted hides a secret while still telling whether one is set.
func redacted(secret string) string {
	if secret == "" {
		return "(unset)"
	}
	return "[REDACTED]"
}
