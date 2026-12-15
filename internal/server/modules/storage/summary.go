package storage

import (
	"sort"
	"strings"
)

// Summary is the StorageSummary API shape.
type Summary struct {
	TotalBytes     int64         `json:"total_bytes"`
	UsedBytes      int64         `json:"used_bytes"`
	FreeBytes      int64         `json:"free_bytes"`
	AllocatedBytes int64         `json:"allocated_bytes"`
	UsagePct       float64       `json:"usage_pct"`
	OvercommitPct  float64       `json:"overcommit_pct"`
	Pools          int           `json:"pools"`
	ByType         []TypeUsage   `json:"by_type"`
	Backup         BackupUsage   `json:"backup"`
	Warnings       []PoolWarning `json:"warnings"`
}

// TypeUsage is one by_type entry of the summary.
type TypeUsage struct {
	Type       string `json:"type"`
	TotalBytes int64  `json:"total_bytes"`
	UsedBytes  int64  `json:"used_bytes"`
	Pools      int    `json:"pools"`
}

// BackupUsage aggregates backup target capacity.
type BackupUsage struct {
	TotalBytes int64   `json:"total_bytes"`
	UsedBytes  int64   `json:"used_bytes"`
	FreeBytes  int64   `json:"free_bytes"`
	UsagePct   float64 `json:"usage_pct"`
	Targets    int     `json:"targets"`
}

// PoolWarning is a pool at or above alerts.storage_warn_pct.
type PoolWarning struct {
	PoolID   string  `json:"pool_id"`
	Name     string  `json:"name"`
	UsagePct float64 `json:"usage_pct"`
}

// poolCapacity is the capacity row of a pool (summary and watcher input).
type poolCapacity struct {
	ID         string
	Name       string
	Type       string
	TotalBytes int64
	UsedBytes  int64
	Enabled    bool
}

// alertable reports whether the pool takes part in usage warnings: disabled
// pools and pools of unknown size would only produce noise.
func (p poolCapacity) alertable() bool { return p.Enabled && p.TotalBytes > 0 }

// targetCapacity is the capacity row of a backup target.
type targetCapacity struct {
	ID               string
	Name             string
	TotalBytes       int64
	UsedBytes        int64
	WarnThresholdPct int
}

// buildSummary aggregates pools and targets. A shared storage (e.g. a
// Proxmox storage mounted by every node of a cluster) is a single
// storage_pools row, so summing rows counts it once. Free space is summed per
// pool so one over-full pool does not hide the free space of the others.
func buildSummary(pools []poolCapacity, allocated int64, targets []targetCapacity, warnPct float64) Summary {
	s := Summary{
		AllocatedBytes: allocated,
		Pools:          len(pools),
		ByType:         []TypeUsage{},
		Warnings:       []PoolWarning{},
	}
	byType := map[string]*TypeUsage{}
	for _, p := range pools {
		s.TotalBytes += p.TotalBytes
		s.UsedBytes += p.UsedBytes
		s.FreeBytes += freeBytes(p.TotalBytes, p.UsedBytes)
		t := byType[p.Type]
		if t == nil {
			t = &TypeUsage{Type: p.Type}
			byType[p.Type] = t
		}
		t.TotalBytes += p.TotalBytes
		t.UsedBytes += p.UsedBytes
		t.Pools++
		if pct := percentOf(p.UsedBytes, p.TotalBytes); p.alertable() && pct >= warnPct {
			s.Warnings = append(s.Warnings, PoolWarning{PoolID: p.ID, Name: p.Name, UsagePct: pct})
		}
	}
	s.UsagePct = percentOf(s.UsedBytes, s.TotalBytes)
	s.OvercommitPct = percentOf(s.AllocatedBytes, s.TotalBytes)

	for _, t := range byType {
		s.ByType = append(s.ByType, *t)
	}
	// Largest first (chart order), type name as a stable tie-breaker.
	sort.Slice(s.ByType, func(i, j int) bool {
		if s.ByType[i].TotalBytes != s.ByType[j].TotalBytes {
			return s.ByType[i].TotalBytes > s.ByType[j].TotalBytes
		}
		return s.ByType[i].Type < s.ByType[j].Type
	})
	// Fullest first.
	sort.Slice(s.Warnings, func(i, j int) bool {
		if s.Warnings[i].UsagePct != s.Warnings[j].UsagePct {
			return s.Warnings[i].UsagePct > s.Warnings[j].UsagePct
		}
		return strings.ToLower(s.Warnings[i].Name) < strings.ToLower(s.Warnings[j].Name)
	})

	for _, t := range targets {
		s.Backup.TotalBytes += t.TotalBytes
		s.Backup.UsedBytes += t.UsedBytes
		s.Backup.FreeBytes += freeBytes(t.TotalBytes, t.UsedBytes)
	}
	s.Backup.Targets = len(targets)
	s.Backup.UsagePct = percentOf(s.Backup.UsedBytes, s.Backup.TotalBytes)
	return s
}
