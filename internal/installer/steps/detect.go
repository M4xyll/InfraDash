package steps

import (
	"context"
	"io/fs"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Environment is what the installer learned about the host before running.
type Environment struct {
	OS            string // runtime OS (must be linux)
	Arch          string // amd64 | arm64 | other
	ArchSupported bool
	Distro        string // PRETTY_NAME from os-release
	Hostname      string
	IsRoot        bool
	Systemd       bool
	Docker        DockerInfo
	Proxmox       ProxmoxInfo
	Existing      ExistingInstall
}

// DockerInfo describes the local Docker engine.
type DockerInfo struct {
	Socket bool   // /var/run/docker.sock is a unix socket
	Group  string // group owning the socket (usually "docker")
}

// ProxmoxInfo describes a local Proxmox VE installation.
type ProxmoxInfo struct {
	Detected bool   // /etc/pve exists and pveversion is available
	Version  string // pve-manager version, best effort
}

// ExistingInstall describes a previous installation of the agent.
type ExistingInstall struct {
	Binary         bool
	Version        string
	Config         bool
	Unit           bool
	ServiceActive  bool
	Enrolled       bool
	ServerURL      string
	AgentID        string
	AssetID        string
	TLSFingerprint string
	InsecureHTTP   bool
	// Settings are the collector settings of the existing config, valid
	// when SettingsKnown.
	Settings      AgentSettings
	SettingsKnown bool
}

// Any reports whether any trace of a previous installation exists.
func (e ExistingInstall) Any() bool { return e.Binary || e.Config || e.Unit }

// SupportedArch reports whether binaries are published for arch.
func SupportedArch(arch string) bool { return arch == "amd64" || arch == "arm64" }

// Detect inspects the host. It never fails: unknown facts stay zero-valued.
func Detect(ctx context.Context, sys *System, paths Paths) *Environment {
	env := &Environment{OS: sys.GOOS, Arch: sys.GOARCH}
	env.ArchSupported = SupportedArch(env.Arch)
	env.IsRoot = sys.EUID != nil && sys.EUID() == 0
	if sys.Hostname != nil {
		if h, err := sys.Hostname(); err == nil {
			env.Hostname = h
		}
	}
	if data, err := sys.FS.ReadFile(paths.OSRelease); err == nil {
		env.Distro = ParseOSRelease(data)
	}
	if fi, err := sys.FS.Stat(paths.SystemdRunDir); err == nil && fi.IsDir() {
		env.Systemd = true
	}
	env.Docker = detectDocker(ctx, sys, paths)
	env.Proxmox = detectProxmox(ctx, sys, paths)
	env.Existing = detectExisting(ctx, sys, paths, env.Systemd)
	return env
}

func detectDocker(ctx context.Context, sys *System, paths Paths) DockerInfo {
	fi, err := sys.FS.Stat(paths.DockerSocket)
	if err != nil || fi.Mode()&fs.ModeSocket == 0 {
		return DockerInfo{}
	}
	info := DockerInfo{Socket: true, Group: DefaultDockerGrp}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Gid != 0 {
		if g, found, _ := (accounts{sys: sys, paths: paths}).GroupByID(ctx, int(st.Gid)); found {
			info.Group = g.Name
		}
	}
	return info
}

var pveVersionPattern = regexp.MustCompile(`pve-manager/([0-9][0-9A-Za-z.\-]*)`)

func detectProxmox(ctx context.Context, sys *System, paths Paths) ProxmoxInfo {
	fi, err := sys.FS.Stat(paths.PVEDir)
	if err != nil || !fi.IsDir() {
		return ProxmoxInfo{}
	}
	bin, err := sys.Runner.LookPath("pveversion")
	if err != nil {
		return ProxmoxInfo{}
	}
	info := ProxmoxInfo{Detected: true}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if res, err := sys.Runner.Run(cctx, Command{Path: bin}); err == nil {
		if m := pveVersionPattern.FindSubmatch(res.Stdout); m != nil {
			info.Version = string(m[1])
		}
	}
	return info
}

func detectExisting(ctx context.Context, sys *System, paths Paths, systemd bool) ExistingInstall {
	var ex ExistingInstall
	if _, err := sys.FS.Stat(paths.Binary); err == nil {
		ex.Binary = true
	}
	if _, err := sys.FS.Stat(paths.Unit); err == nil {
		ex.Unit = true
	}
	if data, err := sys.FS.ReadFile(paths.Config); err == nil {
		ex.Config = true
		ex.Enrolled, ex.ServerURL, ex.AgentID, ex.TLSFingerprint, ex.InsecureHTTP = parseAgentConfig(data)
		if s, err := ParseAgentSettings(data); err == nil {
			ex.Settings, ex.SettingsKnown = s, true
		}
	} else if _, statErr := sys.FS.Stat(paths.Config); statErr == nil {
		ex.Config = true
	}
	if ex.Binary {
		cli := agentCLI{sys: sys, path: paths.Binary}
		if v, err := cli.version(ctx); err == nil {
			ex.Version = v.Version
		}
		if st, err := cli.status(ctx); err == nil {
			ex.AssetID = st.AssetID
			if ex.ServerURL == "" {
				ex.ServerURL = st.ServerURL
			}
			if st.Enrolled {
				// The agent is the authority on its own enrollment (e.g. a
				// config written by a newer agent with extra fields).
				ex.Enrolled = ex.Enrolled || ex.Config
				if ex.AgentID == "" {
					ex.AgentID = st.AgentID
				}
			}
		}
	}
	if systemd && ex.Unit {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_, err := sys.Runner.Run(cctx, Command{Path: "systemctl", Args: []string{"is-active", "--quiet", UnitName}})
		ex.ServiceActive = err == nil
	}
	return ex
}

// ParseOSRelease returns PRETTY_NAME (or NAME VERSION_ID) from os-release.
func ParseOSRelease(data []byte) string {
	vals := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		vals[k] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	if p := vals["PRETTY_NAME"]; p != "" {
		return p
	}
	return strings.TrimSpace(vals["NAME"] + " " + vals["VERSION_ID"])
}
