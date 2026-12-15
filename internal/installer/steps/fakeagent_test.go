package steps

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// fakeAgentConfig is the part of agent.yaml the fake agent maintains.
type fakeAgentConfig struct {
	ServerURL  string `yaml:"server_url"`
	AgentID    string `yaml:"agent_id"`
	AgentToken string `yaml:"agent_token"`
	Collectors struct {
		Docker  bool   `yaml:"docker"`
		Proxmox string `yaml:"proxmox"`
	} `yaml:"collectors"`
	Proxmox struct {
		URL         string `yaml:"url"`
		TokenID     string `yaml:"token_id"`
		TokenSecret string `yaml:"token_secret"`
		Fingerprint string `yaml:"fingerprint_sha256"`
	} `yaml:"proxmox"`
}

// agent emulates the infradash-agent CLI against the fake FS.
func (r *fakeRunner) agent(c Command) (CmdResult, error) {
	fail := func(msg string) (CmdResult, error) {
		return CmdResult{ExitCode: 1}, &ExitError{Command: c.Path, ExitCode: 1, Stderr: msg}
	}
	switch c.Args[0] {
	case "version":
		return CmdResult{Stdout: []byte(`{"version":"1.4.2","protocol_version":1,"go":"go1.27","os":"linux","arch":"amd64"}`)}, nil
	case "status":
		_, err := r.fs.Stat(r.paths.Config)
		enrolled := err == nil
		st := AgentStatus{Enrolled: enrolled, ServerURL: "srv", Version: "1.4.2"}
		if enrolled {
			st.AgentID, st.AssetID = "agent-1", testAssetID
		}
		if r.started && enrolled {
			now := r.clock.Now()
			st.LastReportAt, st.LastSuccess = &now, true
		}
		b := fmt.Appendf(nil, `{"enrolled":%t,"agent_id":%q,"asset_id":%q,"server_url":"srv","last_report_at":%s,"last_success":%t,"last_error":"","last_inventory_at":null,"version":"1.4.2"}`,
			st.Enrolled, st.AgentID, st.AssetID, jsonTime(st.LastReportAt), st.LastSuccess)
		return CmdResult{Stdout: b}, nil
	case "enroll":
		if !hasEnv(c.Env, EnvEnrollToken+"="+testToken) {
			return fail("invalid_token")
		}
		// Like the real agent, enroll expects the installer to have
		// created the configuration directory.
		if _, err := r.fs.Stat(r.paths.ConfigDir); err != nil {
			return fail("open config: no such directory")
		}
		var cfg fakeAgentConfig
		cfg.ServerURL, cfg.AgentID, cfg.AgentToken = "srv", "agent-1", "ida_secretsecretsecret"
		cfg.Collectors.Docker = flagArg(c.Args, "--docker") == "true"
		cfg.Collectors.Proxmox = flagArg(c.Args, "--proxmox")
		cfg.Proxmox.URL = ProxmoxLocalURL
		if err := r.saveConfig(&cfg); err != nil {
			return CmdResult{}, err
		}
		return CmdResult{Stdout: []byte("enrolled as asset " + testAssetID + "\n")}, nil
	case "configure":
		return r.configure(c)
	}
	return CmdResult{}, nil
}

// configure applies the settings flags like the real command, including
// its refusal to enable Proxmox without a token.
func (r *fakeRunner) configure(c Command) (CmdResult, error) {
	data, err := r.fs.ReadFile(r.paths.Config)
	if err != nil {
		return CmdResult{ExitCode: 1}, &ExitError{Command: c.Path, ExitCode: 1, Stderr: err.Error()}
	}
	var cfg fakeAgentConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return CmdResult{}, err
	}
	args := c.Args[1:]
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if !inline && name != "--docker" && i+1 < len(args) {
			i++
			value = args[i]
		}
		switch name {
		case "--config":
		case "--docker":
			cfg.Collectors.Docker = value == "true"
		case "--proxmox":
			cfg.Collectors.Proxmox = value
		case "--proxmox-url":
			cfg.Proxmox.URL = value
		case "--proxmox-fingerprint":
			cfg.Proxmox.Fingerprint = value
		case "--proxmox-token-id":
			secret := envValue(c.Env, EnvProxmoxTokenSecret)
			if secret == "" {
				return CmdResult{ExitCode: 2}, &ExitError{Command: c.Path, ExitCode: 2, Stderr: "secret missing"}
			}
			cfg.Proxmox.TokenID, cfg.Proxmox.TokenSecret = value, secret
		default:
			return CmdResult{ExitCode: 2}, &ExitError{Command: c.Path, ExitCode: 2, Stderr: "unknown flag " + name}
		}
	}
	if cfg.Collectors.Proxmox == "true" && (cfg.Proxmox.TokenID == "" || cfg.Proxmox.TokenSecret == "") {
		return CmdResult{ExitCode: 1}, &ExitError{Command: c.Path, ExitCode: 1, Stderr: "proxmox: token_id and token_secret are both required"}
	}
	return CmdResult{Stdout: []byte("updated\n")}, r.saveConfig(&cfg)
}

func (r *fakeRunner) saveConfig(cfg *fakeAgentConfig) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return r.fs.WriteFileAtomic(r.paths.Config, data, 0o600)
}

// agentConfig reads back the fake agent's configuration.
func (h *testHost) agentConfig() fakeAgentConfig {
	h.t.Helper()
	var cfg fakeAgentConfig
	data, err := h.fs.ReadFile(h.paths.Config)
	if err != nil {
		h.t.Fatalf("read config: %v", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		h.t.Fatalf("parse config: %v", err)
	}
	return cfg
}

func flagArg(args []string, name string) string {
	for i, a := range args {
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v
		}
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func envValue(env []string, key string) string {
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, key+"="); ok {
			return v
		}
	}
	return ""
}
