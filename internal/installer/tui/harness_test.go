package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/infradash/infradash/internal/installer/demo"
	"github.com/infradash/infradash/internal/installer/session"
	"github.com/infradash/infradash/internal/installer/steps"
)

// newTestSession returns a session on a simulated host (no root needed,
// nothing touched outside a temp dir). speed scales simulated latencies.
func newTestSession(t *testing.T, speed float64, fail string, opts steps.Options) *session.Session {
	t.Helper()
	d, err := demo.New(demo.Config{Speed: speed, FailOnce: fail})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	sess := &session.Session{
		Options: demo.Options(opts), System: d.System, Paths: d.Paths,
		Version: "1.2.3", Demo: true, Interactive: true,
	}
	sess.Env = steps.Detect(context.Background(), d.System, d.Paths)
	return sess
}

// harness drives a Model like the Bubble Tea runtime does, but
// synchronously: commands run one at a time and their messages are fed back
// into Update. Only meant for models without animations (no frame clock).
type harness struct {
	t    *testing.T
	m    *Model
	quit bool
}

func newHarness(t *testing.T, sess *session.Session, w, h int) *harness {
	t.Helper()
	m := New(context.Background(), sess, WithSize(w, h))
	hs := &harness{t: t, m: m}
	t.Cleanup(func() { m.run.stop(10 * time.Second) })
	hs.run(m.Init())
	hs.send(tea.WindowSizeMsg{Width: w, Height: h})
	return hs
}

func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	_, cmd := h.m.Update(msg)
	h.run(cmd)
}

func (h *harness) press(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		h.send(press(k))
	}
}

// run executes cmd and everything it leads to until the model is idle.
func (h *harness) run(cmd tea.Cmd) {
	h.t.Helper()
	queue := []tea.Cmd{cmd}
	for n := 0; len(queue) > 0; n++ {
		if n > 20000 {
			h.t.Fatal("the model never becomes idle")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := execCmd(h.t, c).(type) {
		case nil:
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case tea.QuitMsg:
			h.quit = true
		case frameMsg, spinner.TickMsg:
			h.t.Fatalf("unexpected animation tick %T with animations disabled", msg)
		default:
			_, next := h.m.Update(msg)
			queue = append(queue, next)
		}
	}
}

// view renders the model and strips styling.
func (h *harness) view() string {
	return ansi.Strip(h.m.View().Content)
}

func (h *harness) expectScreen(s screen) {
	h.t.Helper()
	if h.m.screen != s {
		h.t.Fatalf("screen = %d, want %d\n%s", h.m.screen, s, h.view())
	}
}

func execCmd(t *testing.T, c tea.Cmd) tea.Msg {
	t.Helper()
	ch := make(chan tea.Msg, 1)
	go func() { ch <- c() }()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(30 * time.Second):
		t.Fatal("command blocked for 30s")
		return nil
	}
}

// collect runs cmd once and returns the messages it produces (batches
// flattened, nothing fed back): for tests that drive frames by hand.
func collect(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	if cmd == nil {
		return nil
	}
	msg := execCmd(t, cmd)
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, collect(t, c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// press builds the key event whose String() is s.
func press(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	}
	if rest, ok := strings.CutPrefix(s, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: []rune(rest)[0], Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

// fakeClock is a manual time source for animation tests.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func (c *fakeClock) frame() time.Time {
	c.t = c.t.Add(time.Second / fps)
	return c.t
}
