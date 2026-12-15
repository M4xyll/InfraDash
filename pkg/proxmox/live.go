package proxmox

import (
	"context"
	"errors"
	"time"
)

// LiveCounters reads the live counters of the guests of one node ("" = all
// nodes) with a single API call, for frequent ticks between two Discover
// runs. clusterID must come from a previous Snapshot so references match.
// The returned time is the collection time to pass to RateTracker.Update.
func LiveCounters(ctx context.Context, c *Client, clusterID, node string) ([]GuestCounters, time.Time, error) {
	if c == nil {
		return nil, time.Time{}, errors.New("proxmox: live counters: nil client")
	}
	if clusterID == "" {
		return nil, time.Time{}, errors.New("proxmox: live counters: cluster id is required")
	}
	if node != "" {
		if err := validateNode(node); err != nil {
			return nil, time.Time{}, err
		}
	}
	resources, err := c.ClusterResources(ctx, ResourceTypeVM)
	if err != nil {
		return nil, time.Time{}, err
	}
	at := time.Now().UTC()
	return buildLiveCounters(clusterID, guestsInScope(resources, node)), at, nil
}
