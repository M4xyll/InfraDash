package steps

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

func settingsStep() Step {
	return Step{
		ID:     StepSettings,
		Title:  "Agent settings",
		Weight: 0.5,
		Describe: func(c *Context) string {
			return "Apply the Docker and Proxmox choices to " + c.Paths.Config
		},
		Run: runSettings,
	}
}

// runSettings converges the collector settings of agent.yaml to this run's
// choices with "infradash-agent configure" (run as root, it keeps the file's
// owner and mode and writes nothing when nothing changes). The Proxmox
// secret travels through the environment only.
func runSettings(ctx context.Context, c *Context) error {
	data, err := c.Sys.FS.ReadFile(c.Paths.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return Hintf("Re-run with --reenroll and a new token to recreate it.", "config file %s is missing", c.Paths.Config)
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", c.Paths.Config, err)
	}
	cur, err := ParseAgentSettings(data)
	if err != nil {
		return WithHint(fmt.Errorf("%s is not valid YAML", c.Paths.Config), "Fix the file, or re-run with --reenroll and a new token to recreate it.")
	}
	args := SettingsArgs(cur, c)
	if len(args) == 0 {
		c.Note("unchanged")
		return nil
	}
	var env []string
	if tok := c.ProxmoxToken; tok != nil && tok.Secret != "" {
		env = append(env, EnvProxmoxTokenSecret+"="+tok.Secret.Reveal())
	}
	if _, err := c.Exec(ctx, Command{
		Path: c.Paths.Binary,
		Args: append([]string{"configure", "--config", c.Paths.Config}, args...),
		Env:  env,
	}); err != nil {
		return WithHint(fmt.Errorf("update %s: %w", c.Paths.Config, err), "See the log for the agent's output.")
	}
	c.Note("updated (%s)", settingsSummary(args))
	return nil
}

// settingsSummary names what changed, for the step's note.
func settingsSummary(args []string) string {
	var parts []string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--docker="):
			parts = append(parts, "Docker "+strings.TrimPrefix(a, "--docker="))
		case strings.HasPrefix(a, "--proxmox="):
			parts = append(parts, "Proxmox "+strings.TrimPrefix(a, "--proxmox="))
		case a == "--proxmox-token-id":
			parts = append(parts, "Proxmox token")
		case a == "--proxmox-fingerprint":
			parts = append(parts, "certificate pin")
		}
	}
	return strings.Join(parts, ", ")
}
