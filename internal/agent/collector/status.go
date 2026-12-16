package collector

import (
	"sort"
	"sync"
)

// State is the outcome of one collector during a collection.
type State string

// Collector states.
const (
	StateOK          State = "ok"
	StateDisabled    State = "disabled"    // turned off locally or by the server
	StateUnavailable State = "unavailable" // not present on this host (no socket, no /etc/pve…)
	StateFailed      State = "failed"
)

// Collector names used in statuses and logs.
const (
	NameHost        = "host"
	NameCPU         = "cpu"
	NameMemory      = "memory"
	NameLoad        = "load"
	NameFilesystems = "filesystems"
	NameNetwork     = "network"
	NameDocker      = "docker"
	NameProxmox     = "proxmox"
	NameZFS         = "zfs"
	NameSmart       = "smart"
)

// Status describes one collector's outcome (for "check" and logs).
type Status struct {
	Name   string
	State  State
	Detail string // human detail: error message, counts…
}

// statusSet collects statuses from concurrent collectors.
type statusSet struct {
	mu   sync.Mutex
	list []Status
}

func (s *statusSet) add(name string, state State, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.list {
		if s.list[i].Name == name {
			// Keep the worst outcome of a collector reported twice.
			if s.list[i].State != StateFailed {
				s.list[i] = Status{Name: name, State: state, Detail: detail}
			}
			return
		}
	}
	s.list = append(s.list, Status{Name: name, State: state, Detail: detail})
}

func (s *statusSet) sorted() []Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Status(nil), s.list...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
