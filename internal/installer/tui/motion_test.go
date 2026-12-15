package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/infradash/infradash/internal/installer/steps"
)

func TestSplashAndMotionClock(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	sess.Animations = true
	clk := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	m := New(context.Background(), sess, WithClock(clk.now), WithSize(100, 40))
	if m.screen != screenSplash {
		t.Fatalf("animations should start on the splash, got %d", m.screen)
	}
	if !hasFrame(collect(t, m.Init())) {
		t.Fatal("Init must start the frame clock on the splash")
	}
	if !strings.Contains(m.render(), "press any key to skip") {
		t.Error("splash hint missing")
	}

	frames := 0
	for m.screen == screenSplash && frames < 400 {
		m.Update(frameMsg{at: clk.frame()})
		m.ticking = false // the harness plays the runtime: next frame below
		frames++
	}
	if m.screen != screenWelcome {
		t.Fatal("the splash never ended")
	}
	if got := time.Duration(frames) * time.Second / fps; got < splashDuration || got > splashDuration+200*time.Millisecond {
		t.Errorf("splash lasted %v, want about %v", got, splashDuration)
	}

	// Let the entrance spring settle: then the clock must stop.
	settle(t, m, clk)
	_, cmd := m.Update(frameMsg{at: clk.frame()})
	if hasFrame(collect(t, cmd)) {
		t.Error("an idle screen must not keep ticking")
	}
}

func TestSplashSkippedByKey(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	sess.Animations = true
	m := New(context.Background(), sess, WithSize(100, 40))
	m.Update(press("x"))
	if m.screen != screenWelcome {
		t.Fatalf("any key should skip the splash, screen %d", m.screen)
	}
}

func TestChecksStaggerAndPop(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	sess.Animations = true
	clk := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	m := New(context.Background(), sess, WithClock(clk.now), WithSize(100, 40))
	m.Update(press("x"))
	_, cmd := m.Update(press("enter"))
	if m.screen != screenChecks {
		t.Fatalf("screen %d", m.screen)
	}
	if m.checks.rows[0].resolved {
		t.Error("rows must start unresolved (spinner) when animating")
	}
	for _, msg := range collect(t, cmd) {
		if p, ok := msg.(serverProbeMsg); ok {
			m.Update(p)
		}
	}
	if m.checks.canContinue() {
		t.Error("cannot continue before the checklist has resolved")
	}
	settle(t, m, clk)
	if !m.checks.canContinue() {
		t.Fatalf("checks did not resolve:\n%s", m.render())
	}
	for i, r := range m.checks.rows {
		if !r.pop.settled() {
			t.Errorf("row %d still popping", i)
		}
	}
}

func TestViewsRenderAtAllSizes(t *testing.T) {
	sizes := [][2]int{{20, 8}, {50, 20}, {80, 24}, {100, 40}, {200, 60}}
	profiles := []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI, colorprofile.ASCII}
	sess := newTestSession(t, 60, "", steps.Options{})
	h := newHarness(t, sess, 100, 40)
	visit := func(label string) {
		for _, p := range profiles {
			h.send(tea.ColorProfileMsg{Profile: p})
			for _, sz := range sizes {
				h.send(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
				out := h.view()
				if out == "" {
					t.Errorf("%s: empty view at %dx%d", label, sz[0], sz[1])
				}
				if sz[0] >= minCardWidth+2 {
					for _, line := range strings.Split(out, "\n") {
						if w := ansi.StringWidth(line); w > sz[0] {
							t.Errorf("%s/%v: line of %d cells at width %d: %q", label, p, w, sz[0], line)
							break
						}
					}
				}
			}
		}
		h.send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		h.send(tea.WindowSizeMsg{Width: 100, Height: 40})
	}
	visit("welcome")
	h.press("enter")
	visit("checks")
	h.press("enter")
	visit("configure")
	h.submitForm()
	visit("review")
	h.press("enter")
	visit("done")
}

// settle advances frames until no animation is in flight.
func settle(t *testing.T, m *Model, clk *fakeClock) {
	t.Helper()
	for i := 0; m.needsFrames(); i++ {
		if i > 2000 {
			t.Fatal("animations never settle")
		}
		m.Update(frameMsg{at: clk.frame()})
		m.ticking = false
	}
}

func hasFrame(msgs []tea.Msg) bool {
	for _, msg := range msgs {
		if _, ok := msg.(frameMsg); ok {
			return true
		}
	}
	return false
}
