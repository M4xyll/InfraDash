package collector

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// Live stats limits (agent-protocol.md §7): containers whose stats do not
// fit in the budget are skipped for this tick.
const (
	dockerStatsConcurrency = 4
	dockerStatsBudget      = 3 * time.Second
)

// dockerCollector reports containers (inventory) and their live usage.
type dockerCollector struct {
	client *dockerClient
	now    func() time.Time

	mu      sync.Mutex
	prev    map[string]containerSample // by container id, running containers only
	runtime string                     // "docker" or "podman", cached once known
}

func newDockerCollector(socket string, now func() time.Time) *dockerCollector {
	return &dockerCollector{client: newDockerClient(socket), now: now, prev: map[string]containerSample{}}
}

// available reports whether the socket exists.
func (d *dockerCollector) available() bool { return d.client.socketPresent() }

// listContainers returns the valid containers (capped) and whether the list
// had to be truncated.
func (d *dockerCollector) listContainers(ctx context.Context) ([]dockerContainer, bool, error) {
	if !d.available() {
		return nil, false, errDockerUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, dockerRequestTimeout)
	defer cancel()
	raw, err := d.client.list(ctx)
	if err != nil {
		return nil, false, err
	}
	out := make([]dockerContainer, 0, len(raw))
	for _, c := range raw {
		c.ID = strings.ToLower(c.ID)
		if validContainerID(c.ID) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	truncated := len(out) > protocol.MaxContainers
	if truncated {
		out = out[:protocol.MaxContainers]
	}
	return out, truncated, nil
}

// live returns one report per container: state only for stopped ones, usage
// for running/paused ones whose stats arrived within the budget.
func (d *dockerCollector) live(ctx context.Context) ([]protocol.GuestReport, error) {
	list, _, err := d.listContainers(ctx)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	prev := d.prev
	d.mu.Unlock()

	reports := make([]*protocol.GuestReport, len(list))
	samples := make([]*containerSample, len(list))
	budget, cancel := context.WithTimeout(ctx, dockerStatsBudget)
	defer cancel()
	sem := make(chan struct{}, dockerStatsConcurrency)
	var wg sync.WaitGroup

loop:
	for i, c := range list {
		ref := protocol.DockerContainerRef(c.ID)
		if !hasLiveStats(c.State) {
			reports[i] = &protocol.GuestReport{ExternalRef: ref, State: sanitizeText(c.State, 32)}
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-budget.Done():
			break loop // budget exhausted: remaining containers are skipped this tick
		}
		wg.Add(1)
		go func(i int, c dockerContainer, ref string) {
			defer wg.Done()
			defer func() { <-sem }()
			st, err := d.client.stats(budget, c.ID)
			if err != nil {
				return
			}
			var p *containerSample
			if s, ok := prev[c.ID]; ok {
				p = &s
			}
			rep, sample := containerReport(ref, sanitizeText(c.State, 32), st, p, d.now())
			reports[i], samples[i] = &rep, &sample
		}(i, c, ref)
	}
	wg.Wait()

	next := make(map[string]containerSample, len(list))
	out := make([]protocol.GuestReport, 0, len(list))
	for i, c := range list {
		switch {
		case samples[i] != nil:
			next[c.ID] = *samples[i]
		case hasLiveStats(c.State):
			if p, ok := prev[c.ID]; ok {
				next[c.ID] = p // skipped this tick: keep the older baseline
			}
		}
		if reports[i] != nil {
			out = append(out, *reports[i])
		}
	}
	d.mu.Lock()
	d.prev = next
	d.mu.Unlock()
	return out, nil
}

// hasLiveStats reports whether a container state exposes cgroup stats.
func hasLiveStats(state string) bool { return state == "running" || state == "paused" }

// containers returns the inventory list (labels and environment are never
// read) and whether it was truncated.
func (d *dockerCollector) containers(ctx context.Context) ([]protocol.Container, bool, error) {
	list, truncated, err := d.listContainers(ctx)
	if err != nil {
		return []protocol.Container{}, false, err
	}
	runtimeName := d.runtimeName(ctx)
	out := make([]protocol.Container, 0, len(list))
	for _, c := range list {
		out = append(out, protocol.Container{
			ExternalRef: protocol.DockerContainerRef(c.ID),
			ID:          c.ID,
			Name:        containerName(c),
			Image:       sanitizeText(c.Image, 512),
			State:       sanitizeText(c.State, 32),
			Status:      sanitizeText(c.Status, 128),
			Runtime:     runtimeName,
			CreatedAt:   time.Unix(max(c.Created, 0), 0).UTC(),
			Ports:       formatPorts(c.Ports),
		})
	}
	return out, truncated, nil
}

// runtimeName identifies the engine behind the socket ("docker" or
// "podman", whose compat API serves the same socket protocol).
func (d *dockerCollector) runtimeName(ctx context.Context) string {
	d.mu.Lock()
	known := d.runtime
	d.mu.Unlock()
	if known != "" {
		return known
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	v, err := d.client.version(ctx)
	if err != nil {
		return "docker"
	}
	name := "docker"
	if strings.Contains(strings.ToLower(v.Platform.Name), "podman") {
		name = "podman"
	}
	for _, c := range v.Components {
		if strings.Contains(strings.ToLower(c.Name), "podman") {
			name = "podman"
		}
	}
	d.mu.Lock()
	d.runtime = name
	d.mu.Unlock()
	return name
}

func (d *dockerCollector) close() { d.client.close() }

// containerName returns the primary name without the leading "/".
func containerName(c dockerContainer) string {
	for _, n := range c.Names {
		if n = strings.TrimPrefix(strings.TrimSpace(n), "/"); n != "" {
			return sanitizeText(n, 255)
		}
	}
	return c.ID[:12]
}

// formatPorts renders ports like the docker CLI: "0.0.0.0:443->443/tcp",
// "[::]:443->443/tcp" or "80/tcp" for exposed-only ports; sorted, unique.
func formatPorts(ports []dockerPort) []string {
	out := make([]string, 0, len(ports))
	for _, p := range ports {
		if p.PrivatePort == 0 {
			continue
		}
		proto := strings.ToLower(p.Type)
		if proto != "udp" && proto != "sctp" {
			proto = "tcp"
		}
		var s string
		if p.PublicPort > 0 {
			host := p.IP
			if host == "" {
				host = "0.0.0.0"
			}
			if ip := net.ParseIP(host); ip == nil {
				continue
			}
			s = fmt.Sprintf("%s->%d/%s", net.JoinHostPort(host, strconv.Itoa(int(p.PublicPort))), p.PrivatePort, proto)
		} else {
			s = fmt.Sprintf("%d/%s", p.PrivatePort, proto)
		}
		out = appendUniqueString(out, s)
	}
	sort.Strings(out)
	return out
}
