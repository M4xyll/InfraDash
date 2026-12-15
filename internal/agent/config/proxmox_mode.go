package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ProxmoxMode selects the Proxmox collector: auto (enabled when /etc/pve
// exists and a token is configured), true (always) or false (never).
type ProxmoxMode string

// Proxmox collector modes.
const (
	ProxmoxAuto ProxmoxMode = "auto"
	ProxmoxOn   ProxmoxMode = "true"
	ProxmoxOff  ProxmoxMode = "false"
)

// ParseProxmoxMode accepts auto|true|false (and the usual boolean spellings).
func ParseProxmoxMode(s string) (ProxmoxMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "auto", "":
		return ProxmoxAuto, nil
	case "true", "yes", "on", "1":
		return ProxmoxOn, nil
	case "false", "no", "off", "0":
		return ProxmoxOff, nil
	default:
		return "", fmt.Errorf("invalid proxmox mode %q (want auto, true or false)", s)
	}
}

// String implements fmt.Stringer.
func (m ProxmoxMode) String() string { return string(m) }

// UnmarshalYAML accepts both the YAML booleans (proxmox: true) and strings
// (proxmox: auto / "true").
func (m *ProxmoxMode) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: collectors.proxmox must be auto, true or false", node.Line)
	}
	parsed, err := ParseProxmoxMode(node.Value)
	if err != nil {
		return fmt.Errorf("line %d: collectors.%w", node.Line, err)
	}
	*m = parsed
	return nil
}

// MarshalYAML writes true/false as YAML booleans and auto as a string.
func (m ProxmoxMode) MarshalYAML() (any, error) {
	switch m {
	case ProxmoxOn:
		return true, nil
	case ProxmoxOff:
		return false, nil
	default:
		return string(ProxmoxAuto), nil
	}
}
