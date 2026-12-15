package notifications

import (
	"fmt"
	"testing"
	"time"
)

// fakeClock is a manually advanced clock.
type fakeClock struct{ t time.Time }

func newFakeClock() *fakeClock { return &fakeClock{t: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func assetMsg(event, assetID string) *Message {
	return &Message{Event: event, Subject: "asset:" + assetID, Title: assetID + " " + event}
}

func eventNames(msgs []channelMessage) []string {
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, m.channelID+":"+m.msg.Event)
	}
	return out
}

func TestDamperSuppressesRepeatsWithinWindow(t *testing.T) {
	clk := newFakeClock()
	d := newDamper(time.Minute)
	if !d.admit("c1", assetMsg(EventAssetDown, "a"), clk.Now()) {
		t.Fatal("first notification must pass")
	}
	clk.Advance(10 * time.Second)
	if !d.admit("c1", assetMsg(EventAssetUp, "a"), clk.Now()) {
		t.Fatal("a different event for the subject must pass")
	}
	if !d.admit("c2", assetMsg(EventAssetDown, "a"), clk.Now()) {
		t.Fatal("damping is per channel")
	}
	if !d.admit("c1", assetMsg(EventAssetDown, "b"), clk.Now()) {
		t.Fatal("damping is per subject")
	}
	clk.Advance(10 * time.Second) // t=20s
	if d.admit("c1", assetMsg(EventAssetDown, "a"), clk.Now()) {
		t.Fatal("repeated down within 60 s must be held back")
	}
	clk.Advance(30 * time.Second) // t=50s: not due yet
	if got := d.flush(clk.Now()); len(got) != 0 {
		t.Fatalf("released too early: %v", eventNames(got))
	}
	clk.Advance(10 * time.Second) // t=60s: due, latest state is down, channel shows up
	got := d.flush(clk.Now())
	if len(got) != 1 || got[0].channelID != "c1" || got[0].msg.Event != EventAssetDown {
		t.Fatalf("pending down must be released at the end of the window, got %v", eventNames(got))
	}
	// Released counts as sent: another down right away is damped again.
	if d.admit("c1", assetMsg(EventAssetDown, "a"), clk.Now()) {
		t.Fatal("down just released must restart the window")
	}
}

func TestDamperDropsSupersededAndRedundantPending(t *testing.T) {
	clk := newFakeClock()
	d := newDamper(time.Minute)
	d.admit("c", assetMsg(EventAssetDown, "a"), clk.Now()) // t=0 sent
	clk.Advance(5 * time.Second)
	d.admit("c", assetMsg(EventAssetUp, "a"), clk.Now()) // t=5 sent
	clk.Advance(5 * time.Second)
	if d.admit("c", assetMsg(EventAssetDown, "a"), clk.Now()) { // t=10 pending (due 60)
		t.Fatal("flap must be damped")
	}
	clk.Advance(5 * time.Second)
	if d.admit("c", assetMsg(EventAssetUp, "a"), clk.Now()) { // t=15 pending (due 65)
		t.Fatal("flap must be damped")
	}
	clk.Advance(45 * time.Second) // t=60: pending down is superseded by the newer up
	if got := d.flush(clk.Now()); len(got) != 0 {
		t.Fatalf("superseded down must be dropped, got %v", eventNames(got))
	}
	clk.Advance(5 * time.Second) // t=65: pending up equals what the channel shows
	if got := d.flush(clk.Now()); len(got) != 0 {
		t.Fatalf("redundant up must be dropped, got %v", eventNames(got))
	}
	clk.Advance(time.Minute)
	d.flush(clk.Now())
	if d.size() != 0 {
		t.Fatalf("quiet subjects must be forgotten, %d left", d.size())
	}
}

func TestDamperAllowsAfterWindowAndIgnoresUnsubjected(t *testing.T) {
	clk := newFakeClock()
	d := newDamper(time.Minute)
	d.admit("c", assetMsg(EventAssetDown, "a"), clk.Now())
	clk.Advance(time.Minute)
	if !d.admit("c", assetMsg(EventAssetDown, "a"), clk.Now()) {
		t.Fatal("same event after the window must pass")
	}
	for i := 0; i < 5; i++ {
		if !d.admit("c", &Message{Event: eventTest}, clk.Now()) {
			t.Fatal("messages without subject are never damped")
		}
	}
	// A newer message for the same event replaces the pending one.
	clk.Advance(10 * time.Second)
	m1 := &Message{Event: EventStorageThreshold, Subject: "storage:pool:p", Title: "86%"}
	m2 := &Message{Event: EventStorageThreshold, Subject: "storage:pool:p", Title: "90%"}
	d.admit("c", m1, clk.Now())
	clk.Advance(time.Second)
	if d.admit("c", m2, clk.Now()) {
		t.Fatal("repeat must be damped")
	}
	clk.Advance(time.Minute)
	// The channel already shows storage.threshold for the subject: redundant.
	if got := d.flush(clk.Now()); len(got) != 0 {
		t.Fatalf("redundant repeat must be dropped, got %v", eventNames(got))
	}
}

func TestAggregatorFoldsBursts(t *testing.T) {
	clk := newFakeClock()
	a := newAggregator(10, 10*time.Second)
	sent := 0
	for i := 0; i < 10; i++ {
		if a.add("c", assetMsg(EventAssetDown, fmt.Sprint(i)), clk.Now()) != nil {
			sent++
		}
		clk.Advance(100 * time.Millisecond)
	}
	if sent != 10 {
		t.Fatalf("the first 10 messages are sent individually, got %d", sent)
	}
	for i := 10; i < 25; i++ {
		if a.add("c", assetMsg(EventAssetDown, fmt.Sprint(i)), clk.Now()) != nil {
			t.Fatalf("message %d of the burst must be buffered", i)
		}
		clk.Advance(100 * time.Millisecond)
	}
	// Another channel is unaffected.
	if a.add("other", assetMsg(EventAssetDown, "x"), clk.Now()) == nil {
		t.Fatal("bursts are per channel")
	}
	if got := a.flush(clk.Now()); len(got) != 0 {
		t.Fatalf("summary sent before the window closed: %v", eventNames(got))
	}
	clk.Advance(10 * time.Second)
	got := a.flush(clk.Now())
	if len(got) != 1 || got[0].channelID != "c" || got[0].msg.Event != eventSummary {
		t.Fatalf("expected one summary, got %v", eventNames(got))
	}
	data := got[0].msg.Data.(summaryData)
	if data.Count != 15 || data.Counts[EventAssetDown] != 15 || len(data.Items) != 15 {
		t.Fatalf("summary data %+v", data)
	}
	if got[0].msg.Title != "15 notifications in a burst" {
		t.Fatalf("title %q", got[0].msg.Title)
	}
	// Storm over: individual messages resume.
	clk.Advance(10 * time.Second)
	if a.add("c", assetMsg(EventAssetUp, "z"), clk.Now()) == nil {
		t.Fatal("after the storm messages are sent individually again")
	}
}

func TestAggregatorSingleBufferedMessageIsSentAsIs(t *testing.T) {
	clk := newFakeClock()
	a := newAggregator(3, 10*time.Second)
	for i := 0; i < 3; i++ {
		a.add("c", assetMsg(EventAssetDown, fmt.Sprint(i)), clk.Now())
	}
	last := assetMsg(EventAssetDown, "last")
	if a.add("c", last, clk.Now()) != nil {
		t.Fatal("4th message within the window must be buffered")
	}
	clk.Advance(10 * time.Second)
	got := a.flush(clk.Now())
	if len(got) != 1 || got[0].msg != last {
		t.Fatalf("a burst of one is delivered unchanged, got %v", eventNames(got))
	}
	clk.Advance(10 * time.Second)
	a.flush(clk.Now())
	if len(a.channels) != 0 {
		t.Fatal("idle channels must be forgotten")
	}
}

func TestAggregatorOverflowIsCounted(t *testing.T) {
	clk := newFakeClock()
	a := newAggregator(1, 10*time.Second)
	a.add("c", assetMsg(EventAssetDown, "0"), clk.Now())
	for i := 0; i < burstMaxItems+20; i++ {
		ev := EventAssetDown
		if i%2 == 1 {
			ev = EventMonitorDown
		}
		m := assetMsg(ev, fmt.Sprint(i))
		m.Severity = sevCritical
		a.add("c", m, clk.Now())
	}
	clk.Advance(10 * time.Second)
	got := a.flush(clk.Now())
	data := got[0].msg.Data.(summaryData)
	if data.Count != burstMaxItems+20 || len(data.Items) != burstMaxItems || !data.Truncated {
		t.Fatalf("count=%d items=%d truncated=%v", data.Count, len(data.Items), data.Truncated)
	}
	if data.Counts[EventAssetDown]+data.Counts[EventMonitorDown] != burstMaxItems+20 {
		t.Fatalf("counts %v", data.Counts)
	}
	if got[0].msg.Severity != sevCritical {
		t.Fatal("summary takes the highest severity")
	}
}
