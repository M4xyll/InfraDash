package steps

import (
	"strings"

	"gopkg.in/yaml.v3"
)

// AgentSettings are the collector settings of agent.yaml that the installer
// converges on every run, enrolled now or not: a re-run with another
// --docker/--proxmox choice must reach the agent, not only the unit and the
// groups (agent-protocol.md §7, "infradash-agent configure").
type AgentSettings struct {
	Docker             bool
	Proxmox            string // auto | true | false
	ProxmoxURL         string
	ProxmoxTokenID     string
	ProxmoxToken       bool // a token id and secret are configured
	ProxmoxFingerprint string
}

// agentSettingsFile is the YAML subset read by ParseAgentSettings. Modes are
// strings: yaml.v3 decodes "proxmox: true" (a YAML boolean) as "true".
type agentSettingsFile struct {
	Collectors struct {
		Docker  *bool  `yaml:"docker"`
		Proxmox string `yaml:"proxmox"`
	} `yaml:"collectors"`
	Proxmox struct {
		URL         string `yaml:"url"`
		TokenID     string `yaml:"token_id"`
		TokenSecret string `yaml:"token_secret"`
		Fingerprint string `yaml:"fingerprint_sha256"`
	} `yaml:"proxmox"`
}

// ParseAgentSettings reads the collector settings, with the agent's defaults
// for absent keys. The Proxmox secret is only tested for presence.
func ParseAgentSettings(data []byte) (AgentSettings, error) {
	var f agentSettingsFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return AgentSettings{}, err
	}
	s := AgentSettings{
		Docker:             f.Collectors.Docker == nil || *f.Collectors.Docker, // the agent defaults to true
		Proxmox:            normalizeProxmoxMode(f.Collectors.Proxmox),
		ProxmoxURL:         strings.TrimSpace(f.Proxmox.URL),
		ProxmoxTokenID:     strings.TrimSpace(f.Proxmox.TokenID),
		ProxmoxFingerprint: strings.TrimSpace(f.Proxmox.Fingerprint),
	}
	if s.ProxmoxURL == "" {
		s.ProxmoxURL = ProxmoxLocalURL
	}
	s.ProxmoxToken = s.ProxmoxTokenID != "" && strings.TrimSpace(f.Proxmox.TokenSecret) != ""
	return s, nil
}

// normalizeProxmoxMode maps the spellings the agent accepts to auto|true|false.
func normalizeProxmoxMode(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on", "1":
		return "true"
	case "false", "no", "off", "0":
		return "false"
	default:
		return "auto"
	}
}

// LocalProxmoxURL reports whether the settings point at this node's API
// (the only endpoint whose certificate the installer can pin).
func (s AgentSettings) LocalProxmoxURL() bool {
	return strings.TrimRight(s.ProxmoxURL, "/") == ProxmoxLocalURL
}

// SettingsArgs returns the "infradash-agent configure" flags that bring cur
// to this run's choices, or nil when nothing changes. Proxmox is only
// touched when the Proxmox step produced a token to (re)configure or the
// user explicitly disabled it: "auto" never rewrites a working setup.
func SettingsArgs(cur AgentSettings, c *Context) []string {
	var args []string
	if cur.Docker != c.DockerGranted {
		args = append(args, "--docker="+boolString(c.DockerGranted))
	}
	switch tok := c.ProxmoxToken; {
	case tok != nil && !tok.Custom:
		if cur.Proxmox != "true" {
			args = append(args, "--proxmox=true")
		}
		if !cur.LocalProxmoxURL() {
			args = append(args, "--proxmox-url", ProxmoxLocalURL)
		}
		if tok.Secret != "" {
			args = append(args, "--proxmox-token-id", tok.ID)
		}
		if tok.Fingerprint != "" && !sameFingerprint(cur.ProxmoxFingerprint, tok.Fingerprint) {
			args = append(args, "--proxmox-fingerprint", tok.Fingerprint)
		}
	case tok == nil && c.Options.Proxmox == ChoiceNo && cur.Proxmox != "false":
		args = append(args, "--proxmox=false")
	}
	return args
}

// sameFingerprint compares SHA-256 fingerprints regardless of case and colons.
func sameFingerprint(a, b string) bool {
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), ":", "")) }
	return norm(a) == norm(b)
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
