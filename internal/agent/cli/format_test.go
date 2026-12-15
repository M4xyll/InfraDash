package cli

import (
	"testing"
	"time"

	"github.com/infradash/infradash/internal/agent/collector"
	"github.com/infradash/infradash/internal/agent/config"
)

func TestHumanBytes(t *testing.T) {
	cases := map[uint64]string{
		0:                "0 B",
		1023:             "1023 B",
		1024:             "1.0 KiB",
		1536:             "1.5 KiB",
		5 << 30:          "5.0 GiB",
		3 << 40:          "3.0 TiB",
		^uint64(0):       "16.0 EiB",
		10*1024*1024 + 1: "10.0 MiB",
	}
	for in, want := range cases {
		if got := humanBytes(in); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestHumanBps(t *testing.T) {
	cases := map[uint64]string{
		0:             "0 b/s",
		999:           "999 b/s",
		1000:          "1.0 kb/s",
		12_500_000:    "12.5 Mb/s",
		1_000_000_000: "1.0 Gb/s",
	}
	for in, want := range cases {
		if got := humanBps(in); got != want {
			t.Errorf("humanBps(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestHumanDurationAndAgo(t *testing.T) {
	cases := map[time.Duration]string{
		42 * time.Second:                    "42s",
		5 * time.Minute:                     "5m",
		3*time.Hour + 2*time.Minute:         "3h 2m",
		(3*24+4)*time.Hour + 12*time.Minute: "3d 4h 12m",
		2 * 24 * time.Hour:                  "2d 0h 0m",
	}
	for in, want := range cases {
		if got := humanDuration(in); got != want {
			t.Errorf("humanDuration(%v) = %q, want %q", in, got, want)
		}
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := ago(now, now.Add(-90*time.Second)); got != "1m ago" {
		t.Errorf("ago = %q", got)
	}
	if got := ago(now, now.Add(time.Hour)); got != "in the future (clock skew?)" {
		t.Errorf("future ago = %q", got)
	}
}

func TestPercentAndUsage(t *testing.T) {
	if percent(1, 0) != "" || percent(1, 4) != "25%" {
		t.Error("percent")
	}
	if usageText(0, 0) != "-" || usageText(512, 1024) != "512 B / 1.0 KiB (50%)" {
		t.Errorf("usageText = %q", usageText(512, 1024))
	}
	if limitList([]string{"a", "b", "c"}, 2) != "a, b, +1 more" || limitList(nil, 2) != "" {
		t.Error("limitList")
	}
	if joinNonEmpty(" ", "", " debian ", "12") != "debian 12" || joinNonEmpty(" ") != "-" {
		t.Error("joinNonEmpty")
	}
}

func TestMergeStatusesKeepsWorst(t *testing.T) {
	inv := []collector.Status{
		{Name: "docker", State: collector.StateOK, Detail: "3 containers"},
		{Name: "zfs", State: collector.StateUnavailable},
	}
	live := []collector.Status{
		{Name: "docker", State: collector.StateFailed, Detail: "permission denied"},
		{Name: "cpu", State: collector.StateOK},
		{Name: "zfs", State: collector.StateOK},
	}
	got := mergeStatuses(inv, live)
	if len(got) != 3 || got[0].Name != "cpu" || got[1].Name != "docker" || got[2].Name != "zfs" {
		t.Fatalf("order: %+v", got)
	}
	if got[1].State != collector.StateFailed || got[1].Detail != "permission denied" {
		t.Errorf("docker = %+v, want the failure", got[1])
	}
	if got[2].State != collector.StateUnavailable {
		t.Errorf("zfs = %+v, want the worst state", got[2])
	}
	if n := countFailures(inv, live); n != 1 {
		t.Errorf("countFailures = %d", n)
	}
	if n := countFailures(nil); n != 0 {
		t.Errorf("countFailures(nil) = %d", n)
	}
}

func TestProxmoxModeFlag(t *testing.T) {
	var f proxmoxModeFlag
	if f.String() != string(config.ProxmoxAuto) {
		t.Errorf("default = %q", f.String())
	}
	for _, in := range []string{"auto", "true", "false"} {
		if err := f.Set(in); err != nil || f.String() != in {
			t.Errorf("Set(%q): %v, %q", in, err, f.String())
		}
	}
	if err := f.Set("sometimes"); err == nil {
		t.Error("invalid mode accepted")
	}
}

func TestHasRoutableAddress(t *testing.T) {
	cases := []struct {
		in   []string
		want bool
	}{
		{nil, false},
		{[]string{"fe80::1/64"}, false},
		{[]string{"169.254.3.4/16", "127.0.0.1/8"}, false},
		{[]string{"garbage", "fe80::1/64", "192.0.2.10/24"}, true},
		{[]string{"2001:db8::5/64"}, true},
	}
	for _, c := range cases {
		if got := hasRoutableAddress(c.in); got != c.want {
			t.Errorf("hasRoutableAddress(%v) = %v", c.in, got)
		}
	}
}
