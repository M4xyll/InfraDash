// Package collector gathers what the agent reports: live host metrics and
// guest metrics every tick, and the full inventory (host facts, interfaces,
// filesystems, Proxmox guests and storage, Docker containers, ZFS pools) on
// demand. Every collector is isolated: a failure or even a panic is logged
// (rate-limited), shows up in the statuses, and turns the matching
// *_complete flag to false without breaking the rest of the report.
package collector

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/config"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// Toggles carries the optional collectors allowed by the server
// (AgentConfig). The local config can only be restricted further: a
// collector disabled locally stays disabled.
type Toggles struct {
	Docker  bool
	Proxmox bool
}

// AllToggles enables every optional collector the local config allows.
var AllToggles = Toggles{Docker: true, Proxmox: true}

// Options configures New.
type Options struct {
	Config    *config.Config
	UserAgent string // sent to the local Proxmox API
	Logger    *slog.Logger
	Now       func() time.Time // tests; defaults to time.Now
}

// Collector orchestrates the individual collectors. It is safe for
// concurrent use (Live and Inventory may overlap).
type Collector struct {
	log      *slog.Logger
	now      func() time.Time
	problems *problemLog

	host *hostCollector
	cpu  *cpuSampler
	net  *netCollector
	fs   *fsCollector

	docker       *dockerCollector // nil: disabled in the local config
	dockerReason string

	proxmox           *proxmoxCollector // nil: disabled, not a PVE node or no token
	proxmoxReason     string
	proxmoxReasonKind State
	proxmoxApplicable bool // the host is (or is declared to be) a PVE node

	zfs *zfsCollector // nil: zpool or /dev/zfs not available

	pbsDetected bool // the host is a Proxmox Backup Server (passive fact)

	smart *smartCollector // nil: smartctl not available
}

// New builds a collector from the agent configuration. No I/O is performed
// besides detecting optional components (/etc/pve, zpool, /dev/zfs).
func New(o Options) (*Collector, error) {
	if o.Config == nil {
		return nil, errors.New("collector: nil config")
	}
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	c := &Collector{
		log: log, now: now, problems: newProblemLog(log, now),
		host: &hostCollector{}, cpu: &cpuSampler{}, net: newNetCollector("/proc", "/sys", now), fs: newFSCollector(),
		zfs: detectZFS(),
	}
	cfg := o.Config
	c.pbsDetected = DetectPBS()
	if DetectSmart() {
		c.smart = newSmartCollector()
	}
	if cfg.Collectors.Docker {
		c.docker = newDockerCollector(cfg.Collectors.DockerSocket, now)
	} else {
		c.dockerReason = "disabled in the agent config"
	}
	if err := c.setupProxmox(cfg, o.UserAgent); err != nil {
		return nil, err
	}
	return c, nil
}

// setupProxmox decides whether the Proxmox collector runs (agent-protocol.md
// §7: auto = /etc/pve exists and a token is configured).
func (c *Collector) setupProxmox(cfg *config.Config, userAgent string) error {
	detected := DetectProxmox()
	mode := cfg.Collectors.Proxmox
	c.proxmoxApplicable = detected || mode == config.ProxmoxOn
	switch {
	case mode == config.ProxmoxOff:
		c.proxmoxReason, c.proxmoxReasonKind = "disabled in the agent config", StateDisabled
	case mode == config.ProxmoxAuto && !detected:
		c.proxmoxReason, c.proxmoxReasonKind = "not a Proxmox VE node (/etc/pve not found)", StateUnavailable
	case !cfg.ProxmoxTokenConfigured():
		c.proxmoxReason, c.proxmoxReasonKind = "no API token configured (proxmox.token_id / token_secret)", StateUnavailable
	default:
		p, err := newProxmoxCollector(cfg.ProxmoxOptions(userAgent, proxmoxAPITimeout))
		if err != nil {
			return err
		}
		c.proxmox = p
	}
	return nil
}

// Close releases idle connections.
func (c *Collector) Close() {
	if c.docker != nil {
		c.docker.close()
	}
	if c.proxmox != nil {
		c.proxmox.close()
	}
}

// Prime takes baseline samples (CPU times, interface, container and guest
// counters) so the next Live call reports real rates instead of zeros. Call
// it once at startup, about a second before the first Live.
func (c *Collector) Prime(ctx context.Context, t Toggles) {
	_, _ = c.cpu.percent(ctx)
	c.net.prime(ctx)
	_ = c.Live(ctx, t) // docker/proxmox baselines; errors are logged there
}

// RunSmartTests starts the self-tests the server requested on the disks
// smartctl can reach. It is a no-op when SMART is unavailable.
func (c *Collector) RunSmartTests(ctx context.Context, tests []protocol.SmartTestRequest) {
	if c.smart == nil || len(tests) == 0 {
		return
	}
	c.smart.StartTests(ctx, tests, c.log)
}

// run executes one collector step in isolation and records its outcome.
func (c *Collector) run(st *statusSet, name string, fn func() (string, error)) bool {
	var detail string
	err := guard(func() error {
		var err error
		detail, err = fn()
		return err
	})
	if err != nil {
		c.problems.failure(name, err)
		st.add(name, StateFailed, err.Error())
		return false
	}
	c.problems.success(name)
	st.add(name, StateOK, detail)
	return true
}

// capabilities lists the optional features that worked in this collection.
func capabilities(st []Status) []string {
	out := []string{}
	for _, s := range st {
		if s.State != StateOK {
			continue
		}
		switch s.Name {
		case NameDocker:
			out = append(out, protocol.CapDocker)
		case NameProxmox:
			out = append(out, protocol.CapProxmox)
		case NameZFS:
			out = append(out, protocol.CapZFS)
		}
	}
	return out
}
