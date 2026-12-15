package ddos

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
)

const (
	// ovhConcurrency bounds parallel API calls of one sync.
	ovhConcurrency = 4
	// maxOVHEntryLookups bounds per-address detail calls per sync; beyond,
	// auto-mitigated addresses are assumed under attack.
	maxOVHEntryLookups = 50
	// maxOVHStatsCalls bounds traffic statistics calls per sync.
	maxOVHStatsCalls = 10
)

// ovhMitigationEntry is the API model ip.MitigationIp.
type ovhMitigationEntry struct {
	IPOnMitigation string `json:"ipOnMitigation"`
	Auto           bool   `json:"auto"`
	Permanent      bool   `json:"permanent"`
	State          string `json:"state"`
}

// readBlocks reads the mitigation entries of every block, a few blocks at a
// time. Failed blocks are reported as messages (already free of secrets).
func (r *ovhRunner) readBlocks(ctx context.Context, blocks []string) ([]ovhBlock, []string) {
	results := make([]ovhBlock, len(blocks))
	errs := make([]error, len(blocks))
	var lookups atomic.Int32
	var g errgroup.Group
	g.SetLimit(ovhConcurrency)
	for i, block := range blocks {
		results[i] = ovhBlock{Block: block}
		if !mitigationCapable(block) {
			continue
		}
		g.Go(func() (err error) {
			defer func() {
				if p := recover(); p != nil {
					r.m.log.Error("ddos: ovh block read panicked", "integration_id", r.id, "panic", p)
					errs[i] = errors.New("internal error")
				}
			}()
			results[i].Entries, errs[i] = r.readBlock(ctx, block, &lookups)
			return nil
		})
	}
	_ = g.Wait()
	var failures []string
	for i, err := range errs {
		if err != nil {
			failures = append(failures, blocks[i]+": "+err.Error())
		}
	}
	return results, failures
}

// readBlock lists the auto (attack) and manual (permanent) entries of block.
func (r *ovhRunner) readBlock(ctx context.Context, block string, lookups *atomic.Int32) ([]ovhMitigation, error) {
	var autoIPs, manualIPs []string
	if err := r.client.get(ctx, ipPath(block, "mitigation"), url.Values{"auto": {"true"}}, &autoIPs); err != nil {
		return nil, err
	}
	if err := r.client.get(ctx, ipPath(block, "mitigation"), url.Values{"auto": {"false"}}, &manualIPs); err != nil {
		return nil, err
	}
	out := make([]ovhMitigation, 0, len(autoIPs)+len(manualIPs))
	for _, ip := range autoIPs {
		e := ovhMitigation{IP: ip, Auto: true}
		if lookups.Add(1) <= maxOVHEntryLookups {
			// The entry tells whether the mitigation is being removed
			// (attack over) or was made permanent.
			var d ovhMitigationEntry
			if err := r.client.get(ctx, ipPath(block, "mitigation", ip), nil, &d); err == nil {
				e.Auto, e.Permanent, e.State = d.Auto, d.Permanent, d.State
			}
		}
		out = append(out, e)
	}
	for _, ip := range manualIPs {
		out = append(out, ovhMitigation{IP: ip, Auto: false})
	}
	return out, nil
}

// ovhStatsPoint is one sample of /ip/{block}/mitigation/{ip}/stats.
type ovhStatsPoint struct {
	In *struct {
		Bps *float64 `json:"bps"`
		Pps *float64 `json:"pps"`
	} `json:"in"`
}

// addPeaks fills peak bps/pps of ongoing attacks from the mitigation traffic
// statistics, best effort: a bounded number of calls, and a pause when the
// API does not offer the endpoint.
func (r *ovhRunner) addPeaks(ctx context.Context, obs []Observation, active map[string]activeEvent, now time.Time) {
	if !r.m.ovh.statsAllowed(r.id, now) {
		return
	}
	for i := range obs {
		if i >= maxOVHStatsCalls {
			return
		}
		block, _ := obs[i].Details["block"].(string)
		if block == "" {
			continue
		}
		from := now.Add(-10 * time.Minute)
		if cur, ok := active[obs[i].IP]; ok {
			from = cur.StartedAt
		}
		if oldest := now.Add(-24 * time.Hour); from.Before(oldest) {
			from = oldest
		}
		q := url.Values{"from": {from.UTC().Format(time.RFC3339)}, "to": {now.UTC().Format(time.RFC3339)}, "scale": {"1m"}}
		var points []ovhStatsPoint
		err := r.client.get(ctx, ipPath(block, "mitigation", obs[i].IP, "stats"), q, &points)
		if err != nil {
			var apiErr *ovhError
			if errors.As(err, &apiErr) && statsUnsupported(apiErr.Status) {
				r.m.ovh.disableStats(r.id, now)
			}
			return
		}
		obs[i].PeakBps, obs[i].PeakPps = peaksOf(points)
	}
}

func statsUnsupported(status int) bool {
	switch status {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound,
		http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return true
	}
	return false
}

// peaksOf returns the maximum inbound rates of a statistics series.
func peaksOf(points []ovhStatsPoint) (bps, pps *int64) {
	for _, p := range points {
		if p.In == nil {
			continue
		}
		if v, ok := rateValue(p.In.Bps); ok && v != nil {
			bps = maxPtr(bps, v)
		}
		if v, ok := rateValue(p.In.Pps); ok && v != nil {
			pps = maxPtr(pps, v)
		}
	}
	return bps, pps
}
