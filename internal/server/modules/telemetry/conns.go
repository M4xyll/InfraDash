package telemetry

import (
	"sync"
	"time"
)

// connTracker remembers the last published online state of each agent so
// agent.connection_changed is emitted once per transition, whether the
// transition is noticed by a report (online) or by the watcher (offline,
// revoked, deleted, or online when another path missed it).
type connTracker struct {
	mu    sync.Mutex
	ready bool // false until the first snapshot initialised the states
	state map[string]connState
}

type connState struct {
	assetID string
	online  bool
	at      time.Time // when the state was last set
}

func newConnTracker() *connTracker { return &connTracker{state: map[string]connState{}} }

// reported records a successful report at now and tells whether an "online"
// event must be published. Before the tracker is initialised, the state the
// database had before this report decides.
func (c *connTracker) reported(agentID, assetID string, wasOnline bool, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	prev, known := c.state[agentID]
	c.state[agentID] = connState{assetID: assetID, online: true, at: now}
	if known {
		return !prev.online
	}
	return !wasOnline
}

// sync applies a database snapshot taken at takenAt and returns the
// transitions to publish. The first call only initialises the states. A state
// set by a report after the snapshot was taken wins over the snapshot (it is
// more recent), which prevents an offline/online flap.
func (c *connTracker) sync(snapshot []agentConn, takenAt time.Time) []agentConn {
	c.mu.Lock()
	defer c.mu.Unlock()
	publish := c.ready
	c.ready = true
	var changes []agentConn
	seen := make(map[string]bool, len(snapshot))
	for _, s := range snapshot {
		seen[s.AgentID] = true
		prev, known := c.state[s.AgentID]
		if known && prev.at.After(takenAt) {
			continue
		}
		c.state[s.AgentID] = connState{assetID: s.AssetID, online: s.Online, at: takenAt}
		if publish && ((known && prev.online != s.Online) || (!known && s.Online)) {
			changes = append(changes, s)
		}
	}
	for id, st := range c.state {
		if seen[id] || st.at.After(takenAt) {
			continue
		}
		delete(c.state, id) // agent deleted
		if publish && st.online {
			changes = append(changes, agentConn{AgentID: id, AssetID: st.assetID, Online: false})
		}
	}
	return changes
}
