package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/enroll"
	"github.com/infradash/infradash/internal/agent/version"
)

// cmdEnroll implements "infradash-agent enroll".
func cmdEnroll(ctx context.Context, args []string, env Env) int {
	fs := newFlagSet("enroll", "--server URL [flags]", env.Stderr)
	var (
		o    enroll.Options
		mode = proxmoxModeFlag{mode: config.ProxmoxAuto}
	)
	fs.StringVar(&o.ServerURL, "server", "", "InfraDash server URL, e.g. https://dash.example.com (required)")
	fs.StringVar(&o.Token, "token", "", "enrollment token ide_… (prefer the "+enroll.EnvEnrollToken+" environment variable)")
	fs.StringVar(&o.Name, "name", "", "asset name (defaults to the hostname)")
	fs.BoolVar(&o.InsecureHTTP, "insecure-http", false, "allow a plain http:// server URL (LAN/testing only)")
	fs.StringVar(&o.TLSFingerprint, "tls-fingerprint", "", "pin the server certificate by its SHA-256 fingerprint (hex, colons optional)")
	fs.BoolVar(&o.Docker, "docker", true, "collect Docker containers (needs access to the Docker socket)")
	fs.Var(&mode, "proxmox", "Proxmox VE collector: auto, true or false")
	fs.StringVar(&o.ProxmoxURL, "proxmox-url", config.DefaultProxmoxURL, "local Proxmox API URL")
	fs.StringVar(&o.ProxmoxTokenID, "proxmox-token-id", "", "read-only Proxmox API token id (user@realm!name); the secret is read from "+enroll.EnvProxmoxTokenSecret)
	fs.StringVar(&o.ProxmoxFingerprint, "proxmox-fingerprint", "", "pin the Proxmox API certificate by its SHA-256 fingerprint")
	fs.StringVar(&o.ConfigPath, "config", config.DefaultPath, "configuration file to write")
	fs.BoolVar(&o.Force, "force", false, "replace an existing enrollment")
	if code := parseFlags(fs, args, env.Stderr); code >= 0 {
		return code
	}
	if strings.TrimSpace(o.ServerURL) == "" {
		fmt.Fprintln(env.Stderr, "infradash-agent enroll: --server is required")
		fs.Usage()
		return ExitUsage
	}
	o.Proxmox = mode.mode
	if o.Token == "" {
		o.Token = strings.TrimSpace(env.Getenv(enroll.EnvEnrollToken))
	} else {
		fmt.Fprintf(env.Stderr, "note: --token is visible to other local users in the process list; prefer %s\n", enroll.EnvEnrollToken)
	}
	o.ProxmoxTokenSecret = env.Getenv(enroll.EnvProxmoxTokenSecret)

	info := version.New(env.Version)
	p := printer{w: env.Stdout, color: env.useColor(env.Stdout)}
	errp := printer{w: env.Stderr, color: env.useColor(env.Stderr)}
	res, err := enroll.Run(ctx, o, enroll.Deps{
		Version: info.Version, UserAgent: info.UserAgent(), Logger: newLogger(env.Stderr, config.Default().SlogLevel()),
	})
	if err != nil {
		msg := err.Error()
		if !strings.HasPrefix(msg, "enrollment failed") {
			msg = "enrollment failed: " + msg
		}
		errp.fail("%s", msg) // one line: installers show the last line of the output
		return ExitFailure
	}

	name := res.AssetName
	if name == "" {
		name = "this host"
	}
	p.ok("Enrolled %q with %s", name, res.ServerURL)
	p.field("agent id", res.AgentID)
	if res.AssetID != "" {
		p.field("asset", res.ServerURL+"/assets/"+res.AssetID)
	}
	p.field("config", res.ConfigPath+" (mode 0600, contains secrets)")
	if res.FactsWarning != nil {
		p.warn("some host facts could not be collected: %v", res.FactsWarning)
	}
	fmt.Fprintln(env.Stdout, "\nNext: start the service with \"systemctl enable --now infradash-agent\".")
	return ExitOK
}
