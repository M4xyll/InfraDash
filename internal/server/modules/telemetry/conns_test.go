package telemetry

import (
	"testing"
	"time"
)

func TestConnTrackerInitialisesWithoutPublishing(t *testing.T) {
	c := newConnTracker()
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	snap := []agentConn{{AgentID: "a", AssetID: "x", Online: true}, {AgentID: "b", AssetID: "y", Online: false}}
	if ch := c.sync(snap, t0); len(ch) != 0 {
		t.Fatalf("first sync published %v", ch)
	}
	// a goes offline, b comes online, c appears online.
	snap = []agentConn{{AgentID: "a", AssetID: "x"}, {AgentID: "b", AssetID: "y", Online: true}, {AgentID: "c", AssetID: "z", Online: true}}
	ch := c.sync(snap, t0.Add(5*time.Second))
	if len(ch) != 3 {
		t.Fatalf("changes %v", ch)
	}
	// Nothing changed: nothing published.
	if ch := c.sync(snap, t0.Add(10*time.Second)); len(ch) != 0 {
		t.Fatalf("stable snapshot published %v", ch)
	}
	// b deleted while online → offline event with its asset.
	ch = c.sync([]agentConn{{AgentID: "a", AssetID: "x"}, {AgentID: "c", AssetID: "z", Online: true}}, t0.Add(15*time.Second))
	if len(ch) != 1 || ch[0].AgentID != "b" || ch[0].AssetID != "y" || ch[0].Online {
		t.Fatalf("deletion %v", ch)
	}
}

func TestConnTrackerReports(t *testing.T) {
	c := newConnTracker()
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	// Before initialisation the database state decides.
	if !c.reported("a", "x", false, t0) {
		t.Fatal("offline agent reporting must publish online")
	}
	if c.reported("a", "x", true, t0.Add(time.Second)) {
		t.Fatal("second report published again")
	}
	if c.reported("n", "y", true, t0) {
		t.Fatal("agent already online in the database must not publish")
	}

	c.sync([]agentConn{{AgentID: "a", AssetID: "x", Online: true}, {AgentID: "n", AssetID: "y", Online: true}}, t0.Add(2*time.Second))
	// The watcher sees "a" offline...
	ch := c.sync([]agentConn{{AgentID: "a", AssetID: "x"}, {AgentID: "n", AssetID: "y", Online: true}}, t0.Add(40*time.Second))
	if len(ch) != 1 || ch[0].Online {
		t.Fatalf("offline transition %v", ch)
	}
	// ...then it reports again: online is published by the report path.
	if !c.reported("a", "x", false, t0.Add(41*time.Second)) {
		t.Fatal("back online not published")
	}
	// A snapshot taken before that report (stale) must not flap it offline.
	if ch := c.sync([]agentConn{{AgentID: "a", AssetID: "x"}, {AgentID: "n", AssetID: "y", Online: true}}, t0.Add(40500*time.Millisecond)); len(ch) != 0 {
		t.Fatalf("stale snapshot flapped the state: %v", ch)
	}
	// A later snapshot agreeing with the report publishes nothing.
	if ch := c.sync([]agentConn{{AgentID: "a", AssetID: "x", Online: true}, {AgentID: "n", AssetID: "y", Online: true}}, t0.Add(45*time.Second)); len(ch) != 0 {
		t.Fatalf("redundant event %v", ch)
	}
}

func TestAgentLimiter(t *testing.T) {
	l := newAgentLimiter()
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for i := range reportBurst {
		if ok, _ := l.allow("a", 10, now); !ok {
			t.Fatalf("burst report %d refused", i)
		}
	}
	ok, wait := l.allow("a", 10, now)
	if ok || wait <= 0 || wait > 3*time.Second {
		t.Fatalf("over burst: ok=%v wait=%v (4x of 10 s = one every 2.5 s)", ok, wait)
	}
	// Other agents have their own bucket.
	if ok, _ := l.allow("b", 10, now); !ok {
		t.Fatal("agent b limited by agent a")
	}
	// A refused attempt does not consume: after the wait one report passes.
	if ok, _ := l.allow("a", 10, now.Add(wait)); !ok {
		t.Fatal("report after Retry-After refused")
	}
	// A regular agent at its configured rate is never limited.
	reg := newAgentLimiter()
	for i := range 100 {
		if ok, _ := reg.allow("r", 60, now.Add(time.Duration(i)*60*time.Second)); !ok {
			t.Fatalf("regular report %d refused", i)
		}
	}
	// Slower agents get a proportionally lower limit.
	slow := newAgentLimiter()
	for range reportBurst {
		slow.allow("s", 3600, now)
	}
	if ok, wait := slow.allow("s", 3600, now); ok || wait < 10*time.Minute {
		t.Fatalf("hourly agent: ok=%v wait=%v", ok, wait)
	}

	l.prune(now.Add(3*time.Hour), time.Hour)
	if len(l.buckets) != 0 {
		t.Fatalf("idle buckets kept: %d", len(l.buckets))
	}
}

func TestLogThrottle(t *testing.T) {
	th := newLogThrottle(time.Minute)
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	if !th.allow("k", now) || th.allow("k", now.Add(30*time.Second)) || !th.allow("other", now) {
		t.Fatal("throttle within period")
	}
	if !th.allow("k", now.Add(61*time.Second)) {
		t.Fatal("throttle after period")
	}
	th.prune(now.Add(10 * time.Minute))
	if len(th.last) != 0 {
		t.Fatal("prune")
	}
}
