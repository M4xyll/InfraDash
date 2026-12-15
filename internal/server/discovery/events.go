package discovery

import "github.com/infradash/infradash/internal/server/events"

// changeSet accumulates the asset changes made inside a transaction. Events
// are only published after commit so subscribers never observe state that
// was rolled back.
type changeSet struct {
	created []events.InventoryChangedData
	updated []events.InventoryChangedData
	deleted []events.InventoryChangedData
	seen    map[string]bool // asset ids already recorded (one event per asset)
}

func newChangeSet() *changeSet { return &changeSet{seen: map[string]bool{}} }

func (c *changeSet) create(id, kind string) {
	if c.seen[id] {
		return
	}
	c.seen[id] = true
	c.created = append(c.created, events.InventoryChangedData{AssetID: id, Kind: kind})
}

// update records a modification; an asset created (or already updated) in
// the same run is reported once.
func (c *changeSet) update(id, kind string) {
	if c.seen[id] {
		return
	}
	c.seen[id] = true
	c.updated = append(c.updated, events.InventoryChangedData{AssetID: id, Kind: kind})
}

func (c *changeSet) delete(id, kind string) {
	c.seen[id] = true
	c.deleted = append(c.deleted, events.InventoryChangedData{AssetID: id, Kind: kind})
}

// result converts the set into the public Result (lists never nil).
func (c *changeSet) result() *Result {
	return &Result{
		Created: nonNil(c.created),
		Updated: nonNil(c.updated),
		Deleted: nonNil(c.deleted),
	}
}

// publish emits asset.created / asset.updated / asset.deleted for a
// committed change set and drops the live metrics of deleted assets.
func (r *Reconciler) publish(c *changeSet) {
	for _, d := range c.deleted {
		if r.live != nil {
			r.live.Delete(d.AssetID)
		}
	}
	if r.bus == nil {
		return
	}
	for _, d := range c.created {
		r.bus.Publish(events.AssetCreated, d)
	}
	for _, d := range c.updated {
		r.bus.Publish(events.AssetUpdated, d)
	}
	for _, d := range c.deleted {
		r.bus.Publish(events.AssetDeleted, d)
	}
}
