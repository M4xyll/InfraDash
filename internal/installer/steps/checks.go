package steps

import (
	"fmt"
	"strings"
	"time"
)

// CheckStatus is the outcome of a system check.
type CheckStatus int

// Check outcomes.
const (
	CheckOK CheckStatus = iota
	CheckInfo
	CheckWarn
	CheckFail
)

// Check is one line of the system checks screen.
type Check struct {
	ID     string
	Label  string
	Status CheckStatus
	Detail string
	Hint   string
}

// Blocking reports whether the check prevents installation.
func (c Check) Blocking() bool { return c.Status == CheckFail }

// Check identifiers.
const (
	CheckIDRoot     = "root"
	CheckIDOS       = "os"
	CheckIDArch     = "arch"
	CheckIDSystemd  = "systemd"
	CheckIDDocker   = "docker"
	CheckIDProxmox  = "proxmox"
	CheckIDExisting = "existing"
	CheckIDServer   = "server"
)

// LocalChecks evaluates the host requirements from a detected environment.
// It is pure, so the TUI can animate the results and the preflight step can
// enforce exactly the same rules.
func LocalChecks(env *Environment, opts Options) []Check {
	if opts.Mode() != ModeInstall {
		// Removal only needs privileges; missing pieces are simply skipped.
		return []Check{rootCheck(env), osCheck(env), existingCheck(env, opts)}
	}
	return []Check{
		rootCheck(env), osCheck(env), archCheck(env), systemdCheck(env),
		dockerCheck(env, opts), proxmoxCheck(env, opts), existingCheck(env, opts),
	}
}

func rootCheck(env *Environment) Check {
	c := Check{ID: CheckIDRoot, Label: "Administrator privileges"}
	if env.IsRoot {
		c.Detail = "running as root"
		return c
	}
	c.Status = CheckFail
	c.Detail = "the installer must run as root"
	c.Hint = "Re-run with sudo, e.g. sudo infradash-installer (it asks for the token)"
	return c
}

func osCheck(env *Environment) Check {
	c := Check{ID: CheckIDOS, Label: "Operating system"}
	if env.OS != "linux" {
		c.Status = CheckFail
		c.Detail = env.OS + " is not supported"
		c.Hint = "The agent runs on Linux servers and VMs only."
		return c
	}
	c.Detail = "Linux"
	if env.Distro != "" {
		c.Detail = env.Distro
	}
	return c
}

func archCheck(env *Environment) Check {
	c := Check{ID: CheckIDArch, Label: "CPU architecture", Detail: env.Arch}
	if !env.ArchSupported {
		c.Status = CheckFail
		c.Detail = env.Arch + " is not supported"
		c.Hint = "Agent binaries are published for amd64 and arm64."
	}
	return c
}

func systemdCheck(env *Environment) Check {
	c := Check{ID: CheckIDSystemd, Label: "systemd", Detail: "available"}
	if !env.Systemd {
		c.Status = CheckFail
		c.Detail = "systemd is not running"
		c.Hint = "The agent is installed as a systemd service; containers without systemd are not supported."
	}
	return c
}

func dockerCheck(env *Environment, opts Options) Check {
	c := Check{ID: CheckIDDocker, Label: "Docker", Status: CheckInfo}
	switch {
	case !env.Docker.Socket && opts.Docker == ChoiceYes:
		c.Status = CheckWarn
		c.Detail = "--docker yes but no Docker socket was found"
		c.Hint = "Container inventory will stay empty until Docker is installed."
	case !env.Docker.Socket:
		c.Detail = "not detected"
	default:
		c.Status = CheckOK
		c.Detail = "socket found (group " + env.Docker.Group + ")"
	}
	return c
}

func proxmoxCheck(env *Environment, opts Options) Check {
	c := Check{ID: CheckIDProxmox, Label: "Proxmox VE", Status: CheckInfo}
	switch {
	case env.Proxmox.Detected:
		c.Status = CheckOK
		c.Detail = "detected"
		if env.Proxmox.Version != "" {
			c.Detail = "version " + env.Proxmox.Version
		}
	case opts.Proxmox == ChoiceYes:
		c.Status = CheckFail
		c.Detail = "--proxmox yes but Proxmox VE was not found"
		c.Hint = "Use --proxmox auto (default) on hosts that are not Proxmox nodes."
	default:
		c.Detail = "not detected"
	}
	return c
}

func existingCheck(env *Environment, opts Options) Check {
	c := Check{ID: CheckIDExisting, Label: "Existing installation", Status: CheckInfo}
	ex := env.Existing
	if !ex.Any() {
		c.Detail = "none"
		if opts.Mode() != ModeInstall {
			c.Status = CheckWarn
			c.Detail = "nothing to remove"
		}
		return c
	}
	parts := []string{}
	if ex.Version != "" {
		parts = append(parts, "v"+strings.TrimPrefix(ex.Version, "v"))
	}
	if ex.Enrolled {
		parts = append(parts, "enrolled")
	}
	if ex.ServiceActive {
		parts = append(parts, "running")
	}
	c.Detail = "found"
	if len(parts) > 0 {
		c.Detail = "found (" + strings.Join(parts, ", ") + ")"
	}
	if opts.Mode() == ModeInstall {
		if ex.Enrolled && !opts.Reenroll {
			c.Hint = "The binary will be upgraded and the enrollment kept (use --reenroll to replace it)."
		} else if ex.Enrolled {
			c.Status = CheckWarn
			c.Hint = "--reenroll: the host will be enrolled again with the new token."
		}
	}
	return c
}

// ServerCheck converts a probe result into a check line.
func ServerCheck(info ServerInfo, err error) Check {
	c := Check{ID: CheckIDServer, Label: "InfraDash server"}
	if err != nil {
		c.Status = CheckFail
		c.Detail = err.Error()
		c.Hint = HintOf(err)
		return c
	}
	c.Detail = fmt.Sprintf("v%s reachable (%s)", strings.TrimPrefix(info.Version, "v"), info.Latency.Round(time.Millisecond))
	if info.SkewTooLarge() {
		c.Status = CheckWarn
		c.Detail += fmt.Sprintf(", clock off by %s", info.ClockSkew.Abs())
		c.Hint = "Enable time synchronisation (e.g. timedatectl set-ntp true): metrics are timestamped by the server but TLS needs a sane clock."
	}
	return c
}
