package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"strings"

	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/enroll"
)

// configuredSettings is the output of "configure --json": the collector
// settings after the change, without any secret.
type configuredSettings struct {
	Changed            []string `json:"changed"`
	Docker             bool     `json:"docker"`
	Proxmox            string   `json:"proxmox"`
	ProxmoxURL         string   `json:"proxmox_url"`
	ProxmoxTokenID     string   `json:"proxmox_token_id"`
	ProxmoxToken       bool     `json:"proxmox_token"` // a token id and secret are configured
	ProxmoxFingerprint string   `json:"proxmox_fingerprint_sha256"`
}

// cmdConfigure implements "infradash-agent configure": it changes the
// collector settings of an existing configuration (installers run it as root
// on re-runs, so --docker/--proxmox choices reach agent.yaml without a new
// enrollment) and prints the resulting settings. Without flags it only
// prints them. The file keeps its mode and owner; nothing is written when
// nothing changes.
func cmdConfigure(args []string, env Env) int {
	fs := newFlagSet("configure", "[--config PATH] [--json] [setting flags]", env.Stderr)
	var (
		path    = fs.String("config", config.DefaultPath, "configuration file to update")
		asJSON  = fs.Bool("json", false, "print the resulting settings as JSON")
		docker  = fs.Bool("docker", false, "collect Docker containers (needs access to the Docker socket)")
		mode    = proxmoxModeFlag{mode: config.ProxmoxAuto}
		pveURL  = fs.String("proxmox-url", "", "local Proxmox API URL")
		tokenID = fs.String("proxmox-token-id", "", "read-only Proxmox API token id (user@realm!name); the secret is read from "+enroll.EnvProxmoxTokenSecret)
		pin     = fs.String("proxmox-fingerprint", "", "pin the Proxmox API certificate by its SHA-256 fingerprint (empty: verify with the system roots)")
	)
	fs.Var(&mode, "proxmox", "Proxmox VE collector: auto, true or false")
	if code := parseFlags(fs, args, env.Stderr); code >= 0 {
		return code
	}

	var u config.Update
	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if explicit["docker"] {
		u.Docker = docker
	}
	if explicit["proxmox"] {
		u.Proxmox = &mode.mode
	}
	if explicit["proxmox-url"] {
		u.ProxmoxURL = pveURL
	}
	if explicit["proxmox-fingerprint"] {
		u.ProxmoxFingerprint = pin
	}
	if explicit["proxmox-token-id"] {
		secret := strings.TrimSpace(env.Getenv(enroll.EnvProxmoxTokenSecret))
		if strings.TrimSpace(*tokenID) != "" && secret == "" {
			fmt.Fprintf(env.Stderr, "infradash-agent configure: --proxmox-token-id needs the secret in %s\n", enroll.EnvProxmoxTokenSecret)
			return ExitUsage
		}
		u.ProxmoxTokenID, u.ProxmoxTokenSecret = tokenID, &secret
	}

	errp := printer{w: env.Stderr, color: env.useColor(env.Stderr)}
	cfg, warnings, err := config.Load(*path)
	if err != nil {
		errp.fail("%v (run \"infradash-agent enroll\" or the installer first)", err)
		return ExitFailure
	}
	for _, w := range warnings {
		errp.warn("%s", w)
	}
	changed := u.Apply(cfg)
	if len(changed) > 0 {
		if err := config.SaveExisting(*path, cfg); err != nil {
			errp.fail("%v", err)
			return ExitFailure
		}
	}
	out := configuredSettings{
		Changed: changed, Docker: cfg.Collectors.Docker, Proxmox: string(cfg.Collectors.Proxmox),
		ProxmoxURL: cfg.Proxmox.URL, ProxmoxTokenID: cfg.Proxmox.TokenID, ProxmoxToken: cfg.ProxmoxTokenConfigured(),
		ProxmoxFingerprint: cfg.Proxmox.FingerprintSHA256,
	}
	if out.Changed == nil {
		out.Changed = []string{}
	}
	if *asJSON {
		data, _ := json.Marshal(out)
		fmt.Fprintln(env.Stdout, string(data))
		return ExitOK
	}
	printConfigured(printer{w: env.Stdout, color: env.useColor(env.Stdout)}, *path, out)
	return ExitOK
}

func printConfigured(p printer, path string, s configuredSettings) {
	if len(s.Changed) == 0 {
		p.ok("%s unchanged", path)
	} else {
		p.ok("%s updated: %s", path, strings.Join(s.Changed, ", "))
		p.skip("restart the agent to apply: systemctl restart infradash-agent")
	}
	p.field("docker", fmt.Sprintf("%t", s.Docker))
	p.field("proxmox", s.Proxmox)
	if s.ProxmoxToken {
		p.field("proxmox token", s.ProxmoxTokenID)
	}
	if s.ProxmoxFingerprint != "" {
		p.field("proxmox pin", s.ProxmoxFingerprint)
	}
}
