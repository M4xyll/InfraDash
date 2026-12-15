package storage

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildSummaryEmpty(t *testing.T) {
	s := buildSummary(nil, 0, nil, 85)
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"by_type":[]`, `"warnings":[]`, `"pools":0`, `"targets":0`, `"usage_pct":0`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("empty summary %s lacks %s", raw, want)
		}
	}
}

func TestBuildSummary(t *testing.T) {
	pools := []poolCapacity{
		{ID: "1", Name: "local-zfs", Type: "zfs", TotalBytes: 1000, UsedBytes: 900, Enabled: true},
		{ID: "2", Name: "ceph", Type: "ceph", TotalBytes: 4000, UsedBytes: 1000, Enabled: true}, // shared: one row
		{ID: "3", Name: "tank", Type: "zfs", TotalBytes: 1000, UsedBytes: 1200, Enabled: true},  // over-full
		{ID: "4", Name: "off", Type: "dir", TotalBytes: 100, UsedBytes: 99, Enabled: false},
		{ID: "5", Name: "Alpha", Type: "dir", TotalBytes: 0, UsedBytes: 5, Enabled: true}, // unknown size
	}
	targets := []targetCapacity{
		{ID: "t1", Name: "pbs", TotalBytes: 2000, UsedBytes: 500, WarnThresholdPct: 85},
		{ID: "t2", Name: "box", TotalBytes: 1000, UsedBytes: 1500, WarnThresholdPct: 85},
	}
	s := buildSummary(pools, 9000, targets, 85)

	if s.TotalBytes != 6100 || s.UsedBytes != 3204 {
		t.Fatalf("totals %d/%d", s.TotalBytes, s.UsedBytes)
	}
	// Free is summed per pool: tank's overflow must not eat ceph's free space.
	if s.FreeBytes != 100+3000+0+1+0 {
		t.Fatalf("free %d", s.FreeBytes)
	}
	if s.AllocatedBytes != 9000 || s.Pools != 5 {
		t.Fatalf("allocated %d pools %d", s.AllocatedBytes, s.Pools)
	}
	if s.UsagePct != percentOf(3204, 6100) || s.OvercommitPct != percentOf(9000, 6100) {
		t.Fatalf("pcts %v %v", s.UsagePct, s.OvercommitPct)
	}

	wantTypes := []TypeUsage{
		{Type: "ceph", TotalBytes: 4000, UsedBytes: 1000, Pools: 1},
		{Type: "zfs", TotalBytes: 2000, UsedBytes: 2100, Pools: 2},
		{Type: "dir", TotalBytes: 100, UsedBytes: 104, Pools: 2},
	}
	if len(s.ByType) != len(wantTypes) {
		t.Fatalf("by_type %+v", s.ByType)
	}
	for i, w := range wantTypes {
		if s.ByType[i] != w {
			t.Errorf("by_type[%d] = %+v, want %+v", i, s.ByType[i], w)
		}
	}

	// Disabled and unknown-size pools never warn; fullest first.
	if len(s.Warnings) != 2 || s.Warnings[0].PoolID != "3" || s.Warnings[0].UsagePct != 120 ||
		s.Warnings[1].PoolID != "1" || s.Warnings[1].UsagePct != 90 {
		t.Fatalf("warnings %+v", s.Warnings)
	}

	b := s.Backup
	if b.TotalBytes != 3000 || b.UsedBytes != 2000 || b.FreeBytes != 1500 || b.Targets != 2 || b.UsagePct != 66.67 {
		t.Fatalf("backup %+v", b)
	}
}

func TestBuildSummaryWarnThresholdInclusive(t *testing.T) {
	pools := []poolCapacity{{ID: "1", Name: "p", Type: "zfs", TotalBytes: 100, UsedBytes: 85, Enabled: true}}
	if s := buildSummary(pools, 0, nil, 85); len(s.Warnings) != 1 {
		t.Fatalf("85%% must warn at threshold 85: %+v", s.Warnings)
	}
	if s := buildSummary(pools, 0, nil, 86); len(s.Warnings) != 0 {
		t.Fatalf("85%% must not warn at threshold 86: %+v", s.Warnings)
	}
}
