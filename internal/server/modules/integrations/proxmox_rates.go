package integrations

import (
	"sync"

	"github.com/infradash/infradash/pkg/proxmox"
)

// rateTrackers keeps one proxmox.RateTracker per Proxmox integration: rates
// are computed from the counters of successive syncs, so the tracker must
// outlive the (stateless) runners.
type rateTrackers struct {
	mu sync.Mutex
	m  map[string]*proxmox.RateTracker
}

func newRateTrackers() *rateTrackers {
	return &rateTrackers{m: map[string]*proxmox.RateTracker{}}
}

// get returns the tracker of an integration, creating it on first use.
func (t *rateTrackers) get(integrationID string) *proxmox.RateTracker {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr, ok := t.m[integrationID]
	if !ok {
		tr = proxmox.NewRateTracker()
		t.m[integrationID] = tr
	}
	return tr
}

// drop forgets the tracker of a deleted integration.
func (t *rateTrackers) drop(integrationID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.m, integrationID)
}

// retain forgets the trackers of integrations not in ids (catches deletions
// that raced with a running sync, which recreated the tracker).
func (t *rateTrackers) retain(ids []string) {
	keep := make(map[string]bool, len(ids))
	for _, id := range ids {
		keep[id] = true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.m {
		if !keep[id] {
			delete(t.m, id)
		}
	}
}
