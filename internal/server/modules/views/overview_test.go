package views

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/events"
)

func TestIPv4UsableSize(t *testing.T) {
	cases := map[int]int64{32: 1, 31: 2, 30: 2, 29: 6, 24: 254, 16: 65534, 8: 16777214, 0: 4294967294, 33: 0, -1: 0}
	for prefix, want := range cases {
		if got := ipv4UsableSize(prefix); got != want {
			t.Errorf("/%d: got %d, want %d", prefix, got, want)
		}
	}
}

func TestIPv4Totals(t *testing.T) {
	got := ipv4Totals([]v4SubnetUse{{24, 100}, {24, 25}, {31, 1}, {32, 0}, {32, 0}, {32, 1}})
	if got.V4Size != "513" || got.V4Used != 127 || got.V4Free != "386" || got.UtilizationPct != 24.76 {
		t.Fatalf("totals %+v", got)
	}
	empty := ipv4Totals(nil)
	if empty.V4Size != "0" || empty.V4Free != "0" || empty.UtilizationPct != 0 {
		t.Fatalf("empty %+v", empty)
	}
	// An over-consumed subnet (inconsistent data) is clamped on its own: it
	// must not eat the free space of the others.
	over := ipv4Totals([]v4SubnetUse{{30, 4}, {30, 0}})
	if over.V4Free != "2" || over.V4Used != 2 || over.UtilizationPct != 50 {
		t.Fatalf("over %+v", over)
	}
}

func TestCountAssetsHasEveryKey(t *testing.T) {
	got := countAssets([]kindStatusCount{{"server", "up", 3}, {"vm", "down", 2}, {"server", "down", 1}})
	if got.Total != 6 || got.ByKind["server"] != 4 || got.ByKind["container"] != 0 || got.ByStatus["down"] != 3 {
		t.Fatalf("counts %+v", got)
	}
	if len(got.ByKind) != 3 || len(got.ByStatus) != 5 {
		t.Fatalf("missing keys %+v", got)
	}
}

func TestLiveBandwidth(t *testing.T) {
	assets := []apitypes.AssetRef{
		{ID: "s1", Kind: "server", Name: "alpha", Status: "up"},
		{ID: "s2", Kind: "server", Name: "beta", Status: "up"},
		{ID: "v1", Kind: "vm", Name: "guest", Status: "up"},
	}
	live := []events.LiveMetrics{
		{AssetID: "s1", NetRxBps: ptr(int64(300_000_000)), NetTxBps: ptr(int64(100_000_000))},
		{AssetID: "s2", NetRxBps: ptr(int64(100_000_000)), NetTxBps: ptr(int64(500_000_000))},
		{AssetID: "v1", NetRxBps: ptr(int64(900_000_000)), NetTxBps: ptr(int64(0))},
		{AssetID: "c1", NetRxBps: ptr(int64(5))}, // not a server/VM row: ignored
		{AssetID: "s3", CPUPct: ptr(1.0)},        // no traffic data
	}
	bw := liveBandwidth(assets, live, 0, 2000)
	// Servers only: VM traffic already transits its host's uplink.
	if bw.RxBps != 400_000_000 || bw.TxBps != 600_000_000 || bw.CapacityMbps != 2000 || bw.UsagePct != 30 {
		t.Fatalf("bandwidth %+v", bw)
	}
	if len(bw.Top) != 3 || bw.Top[0].Asset.ID != "v1" || bw.Top[1].Asset.ID != "s2" || bw.Top[2].Asset.ID != "s1" {
		t.Fatalf("top %+v", bw.Top)
	}
	// The setting wins over the servers' capacities.
	if bw := liveBandwidth(assets, live, 10_000, 2000); bw.CapacityMbps != 10_000 || bw.UsagePct != 6 {
		t.Fatalf("setting capacity %+v", bw)
	}
	if bw := liveBandwidth(nil, nil, 0, 0); bw.Top == nil || bw.UsagePct != 0 {
		t.Fatalf("empty %+v", bw)
	}
}

func TestAssembleOverviewJSONShape(t *testing.T) {
	o := assembleOverview(overviewRows{
		Agents:  OverviewAgents{Total: 3, Online: 2},
		Storage: OverviewStorage{TotalBytes: 400, UsedBytes: 100, AllocatedBytes: 900},
		Backup:  OverviewBackup{TotalBytes: 0, UsedBytes: 0},
		Subnets: 4,
	}, nil, overviewSettings{InstanceName: "Lab"}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if o.Agents.Offline != 1 || o.Storage.UsagePct != 25 || o.Backup.UsagePct != 0 || o.IPAM.Subnets != 4 {
		t.Fatalf("overview %+v", o)
	}
	raw, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{"problems", "recent_events"} {
		if string(m[list]) != "[]" {
			t.Errorf("%s = %s, want []", list, m[list])
		}
	}
	if string(m["generated_at"]) != `"2026-01-02T03:04:05Z"` || string(m["instance_name"]) != `"Lab"` {
		t.Errorf("header %s %s", m["generated_at"], m["instance_name"])
	}
	var ddos map[string]json.RawMessage
	_ = json.Unmarshal(m["ddos"], &ddos)
	if string(ddos["active_events"]) != "[]" {
		t.Errorf("ddos.active_events = %s", ddos["active_events"])
	}
}
