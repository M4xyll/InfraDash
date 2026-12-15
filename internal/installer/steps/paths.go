package steps

// Well-known names shared with install.sh and the agent (agent-protocol.md §7).
const (
	BinaryName       = "infradash-agent"
	ServiceUser      = "infradash-agent"
	ServiceGroup     = "infradash-agent"
	UnitName         = "infradash-agent.service"
	DefaultDockerGrp = "docker"

	ProxmoxUser      = "infradash@pve"
	ProxmoxTokenName = "agent"
	ProxmoxTokenID   = ProxmoxUser + "!" + ProxmoxTokenName
	ProxmoxRole      = "PVEAuditor"
	ProxmoxLocalURL  = "https://127.0.0.1:8006"

	// Environment variables read by the agent's "enroll" command.
	EnvEnrollToken        = "INFRADASH_ENROLL_TOKEN"
	EnvProxmoxTokenSecret = "INFRADASH_PROXMOX_TOKEN_SECRET"
)

// Paths lists every absolute path the installer touches. They are resolved
// against [System.FS], whose root is "/" in production and a temporary
// directory in tests and demo mode.
type Paths struct {
	Binary        string
	ConfigDir     string
	Config        string
	StateDir      string
	StateFile     string
	Unit          string
	Log           string
	DockerSocket  string
	PVEDir        string
	PVEProxyCert  string // custom/ACME certificate, served by pveproxy when present
	PVECert       string // the node's default certificate (fallback)
	SystemdRunDir string
	OSRelease     string
	Passwd        string
	Group         string
	NologinShells []string
}

// DefaultPaths returns the production layout (agent-protocol.md §7).
func DefaultPaths() Paths {
	return Paths{
		Binary:        "/usr/local/bin/infradash-agent",
		ConfigDir:     "/etc/infradash-agent",
		Config:        "/etc/infradash-agent/agent.yaml",
		StateDir:      "/var/lib/infradash-agent",
		StateFile:     "/var/lib/infradash-agent/state.json",
		Unit:          "/etc/systemd/system/infradash-agent.service",
		Log:           "/var/log/infradash-installer.log",
		DockerSocket:  "/var/run/docker.sock",
		PVEDir:        "/etc/pve",
		PVEProxyCert:  "/etc/pve/local/pveproxy-ssl.pem",
		PVECert:       "/etc/pve/local/pve-ssl.pem",
		SystemdRunDir: "/run/systemd/system",
		OSRelease:     "/etc/os-release",
		Passwd:        "/etc/passwd",
		Group:         "/etc/group",
		NologinShells: []string{"/usr/sbin/nologin", "/sbin/nologin", "/bin/false"},
	}
}
