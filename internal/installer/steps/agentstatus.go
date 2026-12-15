package steps

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// AgentStatus is the output of "infradash-agent status --json"
// (agent-protocol.md §7).
type AgentStatus struct {
	Enrolled        bool       `json:"enrolled"`
	AgentID         string     `json:"agent_id"`
	AssetID         string     `json:"asset_id"`
	AssetName       string     `json:"asset_name,omitempty"` // optional, newer agents
	ServerURL       string     `json:"server_url"`
	LastReportAt    *time.Time `json:"last_report_at"`
	LastSuccess     bool       `json:"last_success"`
	LastError       string     `json:"last_error"`
	LastInventoryAt *time.Time `json:"last_inventory_at"`
	Version         string     `json:"version"`
}

// AgentVersion is the output of "infradash-agent version --json".
type AgentVersion struct {
	Version         string `json:"version"`
	ProtocolVersion int    `json:"protocol_version"`
	Go              string `json:"go"`
	OS              string `json:"os"`
	Arch            string `json:"arch"`
}

// ParseAgentStatus decodes status JSON, tolerating log lines printed before
// the JSON object.
func ParseAgentStatus(out []byte) (AgentStatus, error) {
	var st AgentStatus
	if err := decodeLastJSON(out, &st); err != nil {
		return st, fmt.Errorf("parse agent status: %w", err)
	}
	return st, nil
}

// ParseAgentVersion decodes version JSON.
func ParseAgentVersion(out []byte) (AgentVersion, error) {
	var v AgentVersion
	if err := decodeLastJSON(out, &v); err != nil {
		return v, fmt.Errorf("parse agent version: %w", err)
	}
	return v, nil
}

func decodeLastJSON(out []byte, v any) error {
	s := strings.TrimSpace(string(out))
	if i := strings.Index(s, "{"); i > 0 {
		s = s[i:]
	}
	return json.Unmarshal([]byte(s), v)
}

// agentConfigFile is the subset of agent.yaml the installer reads to detect
// an existing enrollment.
type agentConfigFile struct {
	ServerURL  string `yaml:"server_url"`
	AgentID    string `yaml:"agent_id"`
	AgentToken string `yaml:"agent_token"`
	TLS        struct {
		Fingerprint  string `yaml:"fingerprint_sha256"`
		InsecureHTTP bool   `yaml:"insecure_http"`
	} `yaml:"tls"`
}

// parseAgentConfig extracts enrollment facts without keeping the secret.
func parseAgentConfig(data []byte) (enrolled bool, serverURL, agentID, tlsFingerprint string, insecure bool) {
	var cfg agentConfigFile
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return false, "", "", "", false
	}
	enrolled = strings.TrimSpace(cfg.AgentToken) != "" && strings.TrimSpace(cfg.AgentID) != ""
	return enrolled, strings.TrimSpace(cfg.ServerURL), cfg.AgentID, cfg.TLS.Fingerprint, cfg.TLS.InsecureHTTP
}

// agentCLI runs the installed agent binary.
type agentCLI struct {
	sys  *System
	path string
}

func (a agentCLI) status(ctx context.Context) (AgentStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := a.sys.Runner.Run(ctx, Command{Path: a.path, Args: []string{"status", "--json"}})
	if err != nil {
		return AgentStatus{}, err
	}
	return ParseAgentStatus(res.Stdout)
}

func (a agentCLI) version(ctx context.Context) (AgentVersion, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := a.sys.Runner.Run(ctx, Command{Path: a.path, Args: []string{"version", "--json"}})
	if err != nil {
		return AgentVersion{}, err
	}
	return ParseAgentVersion(res.Stdout)
}
