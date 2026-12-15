package seed

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

var testAnchor = time.Date(2026, 3, 18, 14, 7, 23, 0, time.UTC)

func TestMetricSeriesAreDeterministic(t *testing.T) {
	a, b := mustBuild(t, 42, SizeMedium), mustBuild(t, 42, SizeMedium)
	sa, sb := a.MetricSeries(testAnchor), b.MetricSeries(testAnchor)
	if len(sa) != len(sb) || len(sa) == 0 {
		t.Fatalf("series: %d vs %d", len(sa), len(sb))
	}
	at := testAnchor.Add(-37 * time.Hour)
	for i := range sa {
		if sa[i].Key != sb[i].Key || sa[i].At(at) != sb[i].At(at) {
			t.Fatalf("series %s differs between two builds", sa[i].Key)
		}
	}
}

func TestMetricSeriesCoverReportingAssets(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	keys := map[string]MetricSeries{}
	for _, s := range p.MetricSeries(testAnchor) {
		keys[s.Key] = s
	}
	for _, v := range p.VMs {
		_, has := keys[v.Key]
		switch {
		case !v.Running() && has:
			t.Errorf("stopped VM %s has metrics", v.Name)
		case !v.Discovered && !v.Agent.Enabled && has:
			t.Errorf("VPS %s without agent has metrics", v.Name)
		case v.Running() && v.Discovered && !has:
			t.Errorf("running guest %s has no metrics", v.Name)
		}
	}
	for _, s := range p.Servers {
		ser, ok := keys[s.Key]
		if !ok {
			t.Fatalf("server %s has no metrics", s.Name)
		}
		if want := testAnchor.Add(-s.Agent.OfflineFor); !ser.Until.Equal(want) {
			t.Errorf("server %s: history ends %s, want %s", s.Name, ser.Until, want)
		}
	}
}

// The backfill and live mode must draw the same values: a raw sample is
// the host part of the report an agent sends at the same instant.
func TestRawSamplesMatchLiveReports(t *testing.T) {
	p := mustBuild(t, 7, SizeSmall)
	series := p.MetricSeries(testAnchor)
	for _, h := range p.AgentHosts() {
		i := slices.IndexFunc(series, func(s MetricSeries) bool { return s.Key == h.Host.Key })
		if i < 0 {
			t.Fatalf("no series for %s", h.Host.Name)
		}
		at := testAnchor.Add(-time.Hour)
		rep := p.Report(h, at, testAnchor, nil)
		got := series[i].At(at)
		if got.CPU != rep.Metrics.CPUPercent || uint64(got.Rx) != rep.Metrics.NetRxBps || uint64(got.MemUsed) != rep.Metrics.MemoryUsed {
			t.Fatalf("%s: sample %+v does not match the report metrics", h.Host.Name, got)
		}
	}
}

func TestRawAndRollupWindows(t *testing.T) {
	p := mustBuild(t, 42, SizeSmall)
	s := p.MetricSeries(testAnchor)[0]
	var raw []time.Time
	for ts := range s.Raw(testAnchor.Add(-time.Hour), testAnchor) {
		raw = append(raw, ts)
	}
	if len(raw) != 360 {
		t.Fatalf("raw samples in one hour = %d, want 360", len(raw))
	}
	for i, ts := range raw {
		if ts.Unix()%10 != 0 || !ts.Before(testAnchor) || (i > 0 && ts.Sub(raw[i-1]) != RawStep) {
			t.Fatalf("raw sample %d at %s is misplaced", i, ts)
		}
	}
	n := 0
	for r := range s.Rollups(testAnchor.Add(-24*time.Hour), testAnchor) {
		n++
		if r.Bucket.Unix()%300 != 0 || r.Bucket.Add(RollupStep).After(testAnchor) {
			t.Fatalf("bucket %s is not a closed 5-minute bucket", r.Bucket)
		}
		if r.CPUMax < r.CPUAvg || r.RxMax < r.RxAvg || r.TxMax < r.TxAvg || r.Samples != 30 {
			t.Fatalf("incoherent rollup %+v", r)
		}
	}
	if n < 287 || n > 288 {
		t.Fatalf("rollups in a day = %d", n)
	}
}

// The diurnal curve must show: the peak hour carries more traffic than the
// trough, on average over a week.
func TestTrafficFollowsADailyCurve(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	s := p.MetricSeries(testAnchor)[0]
	var peak, trough float64
	for d := 1; d <= 7; d++ {
		day := testAnchor.Truncate(24 * time.Hour).Add(-time.Duration(d) * 24 * time.Hour)
		h := p.Servers[0].Load.PeakHour
		peak += float64(s.At(day.Add(time.Duration(h * float64(time.Hour)))).Rx)
		trough += float64(s.At(day.Add(time.Duration((h + 12) * float64(time.Hour)))).Rx)
	}
	if peak < 1.5*trough {
		t.Fatalf("peak traffic %.0f is not clearly above the trough %.0f", peak/7, trough/7)
	}
}

func TestMonitorHistory(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	for i := range p.Monitors {
		m := &p.Monitors[i]
		var n, failed int
		for r := range m.Results(testAnchor) {
			n++
			if r.OK == m.downAt(r.TS, testAnchor) {
				t.Fatalf("%s: result at %s contradicts the outage plan", m.Name, r.TS)
			}
			if !r.OK {
				failed++
				if r.Error == "" {
					t.Fatalf("%s: failure without error", m.Name)
				}
			} else if r.Latency <= 0 {
				t.Fatalf("%s: success without latency", m.Name)
			}
		}
		if want := int(MonitorHistory / (time.Duration(m.Interval) * time.Second)); n < want-1 || n > want+1 {
			t.Fatalf("%s: %d results, want about %d", m.Name, n, want)
		}
		events, final := m.Replay(testAnchor)
		for j, e := range events {
			if (j%2 == 0) != (e.To == "down") {
				t.Fatalf("%s: events do not alternate down/up: %+v", m.Name, events)
			}
		}
		if m.DownFor > 0 && final.Status != "down" {
			t.Fatalf("%s: down for %s but ends %s", m.Name, m.DownFor, final.Status)
		}
		if len(m.Outages) > 0 && failed == 0 && m.Flap == nil {
			t.Fatalf("%s: planned outages left no failure", m.Name)
		}
	}
}

func TestAssetStatusMirrorsTheEngine(t *testing.T) {
	cases := []struct {
		in             assetSignals
		status, reason string
	}{
		{assetSignals{hasAgent: true, agentOnline: true}, "up", "agent online"},
		{assetSignals{hasAgent: true, agentOnline: true, monitorsUp: 2}, "up", "agent online, 2/2 monitors up"},
		{assetSignals{hasAgent: true, agentOnline: true, monitorsDown: 1}, "degraded", "monitor down"},
		{assetSignals{hasAgent: true, monitorsUp: 1}, "degraded", "agent offline"},
		{assetSignals{monitorsDown: 2}, "down", "2/2 monitors down"},
		{assetSignals{monitorsUp: 1, monitorsDown: 1}, "degraded", "1/2 monitors down"},
		{assetSignals{}, "unknown", ""},
	}
	for _, c := range cases {
		if s, r := assetStatus(c.in); s != c.status || r != c.reason {
			t.Errorf("%+v → %s %q, want %s %q", c.in, s, r, c.status, c.reason)
		}
	}
}

func TestStatusHistory(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	a, b := p.StatusHistory(testAnchor), mustBuild(t, 42, SizeMedium).StatusHistory(testAnchor)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("status history is not deterministic")
	}
	if !slices.IsSortedFunc(a, func(x, y StatusEvent) int { return x.At.Compare(y.At) }) {
		t.Fatal("events are not sorted")
	}
	var offline, assetEvents bool
	for _, e := range a {
		if e.At.After(testAnchor) || e.From == e.To || (e.Asset == "") == (e.Monitor == "") {
			t.Fatalf("bad event %+v", e)
		}
		if e.Asset != "" {
			assetEvents = true
			offline = offline || e.Reason == "agent offline"
		}
	}
	if !offline || !assetEvents {
		t.Fatalf("expected asset events including an agent going offline (offline=%v)", offline)
	}
}

func TestFlapSchedule(t *testing.T) {
	f := &Flap{Every: 10 * time.Minute, Down: 2 * time.Minute, Offset: 3 * time.Minute}
	base := time.Unix(0, 0).Add(3 * time.Minute)
	for _, c := range []struct {
		at   time.Duration
		down bool
	}{{0, true}, {119 * time.Second, true}, {2 * time.Minute, false}, {9 * time.Minute, false}, {10 * time.Minute, true}} {
		if got := f.DownAt(base.Add(c.at)); got != c.down {
			t.Errorf("at +%s: down=%v, want %v", c.at, got, c.down)
		}
	}
	var nilFlap *Flap
	if nilFlap.DownAt(base) {
		t.Error("a nil flap is never down")
	}
}
