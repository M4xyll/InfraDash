package ddos

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestBuildTimeline(t *testing.T) {
	now := time.Date(2026, 3, 1, 0, 30, 0, 0, time.UTC)
	rows := map[string]dayAggregate{
		"2026-03-01": {Attacks: 2, PeakBps: i64(500)},
		"2026-01-31": {Attacks: 1}, // first day of the window
		"2026-01-30": {Attacks: 9}, // outside: ignored
	}
	tl := buildTimeline(now, rows)
	if len(tl) != 30 {
		t.Fatalf("len = %d", len(tl))
	}
	if tl[0].Day != "2026-01-31" || tl[0].Attacks != 1 || tl[0].PeakBps != nil {
		t.Fatalf("first = %+v", tl[0])
	}
	if last := tl[29]; last.Day != "2026-03-01" || last.Attacks != 2 || *last.PeakBps != 500 {
		t.Fatalf("last = %+v", last)
	}
	for i := 1; i < 29; i++ {
		if tl[i].Attacks != 0 || tl[i].PeakBps != nil {
			t.Fatalf("day %s not zero-filled: %+v", tl[i].Day, tl[i])
		}
	}
	if !timelineStart(now).Equal(time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("start = %v", timelineStart(now))
	}
	// A non-UTC clock still produces UTC days.
	paris := time.FixedZone("UTC+2", 2*3600)
	if tl := buildTimeline(time.Date(2026, 3, 1, 1, 0, 0, 0, paris), nil); tl[29].Day != "2026-02-28" {
		t.Fatalf("UTC day expected, got %s", tl[29].Day)
	}
}

func TestDurationSeconds(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Second)
	if d := durationSeconds(start, &end, start.Add(time.Hour)); d != 90 {
		t.Fatalf("ended = %d", d)
	}
	if d := durationSeconds(start, nil, start.Add(time.Minute)); d != 60 {
		t.Fatalf("active = %d", d)
	}
	if d := durationSeconds(start, nil, start.Add(-time.Minute)); d != 0 {
		t.Fatalf("skew = %d", d)
	}
}

func TestIsBlockedAddr(t *testing.T) {
	blocked := []string{"169.254.169.254", "169.254.0.1", "fe80::1", "fd00:ec2::254", "100.100.100.200",
		"0.0.0.0", "0.1.2.3", "::", "224.0.0.1", "ff02::1", "255.255.255.255", "::ffff:169.254.169.254",
		"64:ff9b::a9fe:a9fe"}
	for _, s := range blocked {
		if !isBlockedAddr(netip.MustParseAddr(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
	allowed := []string{"127.0.0.1", "10.0.0.1", "192.168.1.10", "203.0.113.5", "2001:db8::1", "::1", "fd12::1"}
	for _, s := range allowed {
		if isBlockedAddr(netip.MustParseAddr(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}

func TestProviderClientRefusesMetadata(t *testing.T) {
	c := newProviderClient(false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://169.254.169.254/latest/meta-data/", nil)
	_, err := c.Do(req)
	if err == nil {
		t.Fatal("request to the metadata address succeeded")
	}
	if msg := describeRequestError(err); msg != errBlockedDestination.Error() {
		t.Fatalf("message = %q (%v)", msg, err)
	}
}

func TestProviderClientRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("[]")) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			_, _ = w.Write([]byte("[]"))
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			// Same IP, other port: a different host for the client.
			http.Redirect(w, r, other.URL+"/x", http.StatusFound)
		}
	}))
	defer srv.Close()
	c := newProviderClient(false)
	if resp, err := c.Get(srv.URL + "/same"); err != nil {
		t.Fatalf("same-host redirect: %v", err)
	} else {
		resp.Body.Close()
	}
	for _, path := range []string{"/other", "/loop"} {
		_, err := c.Get(srv.URL + path)
		if err == nil {
			t.Fatalf("%s: redirect followed", path)
		}
		if msg := describeRequestError(err); !strings.Contains(msg, "redirect") {
			t.Fatalf("%s: message %q", path, msg)
		}
	}
}

func TestReadLimited(t *testing.T) {
	if _, err := readLimited(strings.NewReader(strings.Repeat("a", maxResponseBytes))); err != nil {
		t.Fatalf("at limit: %v", err)
	}
	if _, err := readLimited(strings.NewReader(strings.Repeat("a", maxResponseBytes+1))); err != errResponseTooLarge {
		t.Fatalf("over limit: %v", err)
	}
}

func TestDescribeRequestErrorHidesURL(t *testing.T) {
	err := &url.Error{Op: "Get", URL: "https://example.net/?api_key=SECRET", Err: &net.OpError{Op: "dial", Err: errTest("connection refused")}}
	if msg := describeRequestError(err); strings.Contains(msg, "SECRET") {
		t.Fatalf("message leaks the URL: %q", msg)
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

func TestNormalizeObservation(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	o, err := normalizeObservation(Observation{
		ExternalID: "  id-1 ", IP: "::ffff:203.0.113.7", Active: false,
		Vector: "UDP\nflood", PeakBps: i64(-1), StartedAt: now.Add(time.Hour), EndedAt: now.Add(2 * time.Hour),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if o.ExternalID != "id-1" || o.IP != "203.0.113.7" || o.Vector != "UDP flood" || o.PeakBps != nil ||
		!o.StartedAt.Equal(now) || !o.EndedAt.Equal(now) || o.Details == nil {
		t.Fatalf("normalized = %+v", o)
	}
	long, err := normalizeObservation(Observation{ExternalID: strings.Repeat("x", 300), IP: "192.0.2.1", Active: true}, now)
	if err != nil || !strings.HasPrefix(long.ExternalID, "sha256:") || len(long.ExternalID) > maxExternalIDLen {
		t.Fatalf("long id = %q, %v", long.ExternalID, err)
	}
	for _, bad := range []Observation{{IP: "192.0.2.1"}, {ExternalID: "a", IP: "192.0.2.0/24"}, {ExternalID: "a\x00", IP: "192.0.2.1"}, {ExternalID: "a", IP: "fe80::1%eth0"}} {
		if _, err := normalizeObservation(bad, now); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	big := map[string]any{"blob": strings.Repeat("x", maxDetailsBytes)}
	if o, _ := normalizeObservation(Observation{ExternalID: "a", IP: "192.0.2.1", Details: big}, now); o.Details["truncated"] != true {
		t.Fatalf("details not bounded")
	}
}

func TestBuildOVHBatch(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	blocks := []ovhBlock{
		{Block: "203.0.113.0/24", Entries: []ovhMitigation{
			{IP: "203.0.113.7", Auto: true, State: "ok"},              // attack, already known
			{IP: "203.0.113.8", Auto: true, State: "creationPending"}, // new attack
			{IP: "203.0.113.9", Auto: true, State: "removalPending"},  // attack over
			{IP: "203.0.113.10", Auto: true, Permanent: true},         // permanent
			{IP: "203.0.113.11", Auto: false, State: "ok"},            // manual = permanent
		}},
		{Block: "198.51.100.0/28"},
		{Block: "2001:db8::/56"},
	}
	active := map[string]activeEvent{"203.0.113.7": {ExternalID: "ovh:203.0.113.7:1700000000", StartedAt: now.Add(-time.Hour)}}
	obs, protected := buildOVHBatch(blocks, active, now)
	if len(obs) != 2 {
		t.Fatalf("obs = %+v", obs)
	}
	if obs[0].ExternalID != "ovh:203.0.113.7:1700000000" || !obs[0].StartedAt.IsZero() || !obs[0].Active {
		t.Fatalf("known attack must keep its id and start: %+v", obs[0])
	}
	if obs[1].ExternalID != "ovh:203.0.113.8:1772366400" || !obs[1].StartedAt.Equal(now) || obs[1].Details["block"] != "203.0.113.0/24" {
		t.Fatalf("new attack = %+v", obs[1])
	}
	byIP := map[string]ProtectedObservation{}
	for _, p := range protected {
		byIP[p.IP] = p
	}
	checks := map[string]ProtectedObservation{
		"203.0.113.0/24":  {IP: "203.0.113.0/24", Mitigation: MitigationAuto, UnderAttack: true},
		"203.0.113.7":     {IP: "203.0.113.7", Mitigation: MitigationAuto, UnderAttack: true},
		"203.0.113.9":     {IP: "203.0.113.9", Mitigation: MitigationAuto},
		"203.0.113.10":    {IP: "203.0.113.10", Mitigation: MitigationPermanent},
		"203.0.113.11":    {IP: "203.0.113.11", Mitigation: MitigationPermanent},
		"198.51.100.0/28": {IP: "198.51.100.0/28", Mitigation: MitigationAuto},
		"2001:db8::/56":   {IP: "2001:db8::/56", Mitigation: MitigationAuto},
	}
	for ip, want := range checks {
		if byIP[ip] != want {
			t.Errorf("%s = %+v, want %+v", ip, byIP[ip], want)
		}
	}
}

func TestOVHBlocksHelpers(t *testing.T) {
	got, err := normalizeOVHBlocks([]string{"203.0.113.7", "198.51.100.0/24", "198.51.100.9/24"})
	if err != nil || strings.Join(got, ",") != "198.51.100.0/24,203.0.113.7/32" {
		t.Fatalf("normalize = %v, %v", got, err)
	}
	if _, err := normalizeOVHBlocks([]string{"nope"}); err == nil {
		t.Fatal("invalid block accepted")
	}
	mon := monitorableBlocks([]string{"10.0.0.0/8", "203.0.113.0/24", "2001:db8::/56", "bogus", "203.0.113.0/24"})
	if strings.Join(mon, ",") != "2001:db8::/56,203.0.113.0/24" {
		t.Fatalf("monitorable = %v", mon)
	}
	if !mitigationCapable("203.0.113.0/24") || mitigationCapable("2001:db8::/56") {
		t.Fatal("mitigationCapable")
	}
}

func TestPeaksOf(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	type in = struct {
		Bps *float64 `json:"bps"`
		Pps *float64 `json:"pps"`
	}
	bps, pps := peaksOf([]ovhStatsPoint{{In: &in{Bps: f(10), Pps: f(3)}}, {In: nil}, {In: &in{Bps: f(30)}}, {In: &in{Pps: f(-1)}}})
	if bps == nil || *bps != 30 || pps == nil || *pps != 3 {
		t.Fatalf("peaks = %v %v", bps, pps)
	}
}
