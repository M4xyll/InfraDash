package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/infradash/infradash/internal/installer/demo"
	"github.com/infradash/infradash/internal/installer/steps"
)

// submitForm presses enter until the form is submitted (enter moves to the
// next field, the last one submits).
func (h *harness) submitForm() {
	h.t.Helper()
	for i := 0; i < 8 && h.m.screen == screenConfigure; i++ {
		h.press("enter")
	}
}

func TestInstallFlowWithoutAnimations(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	h := newHarness(t, sess, 100, 40)
	h.expectScreen(screenWelcome) // no splash without animations
	if !strings.Contains(h.view(), "Install the InfraDash agent") {
		t.Fatalf("welcome view:\n%s", h.view())
	}

	h.press("enter")
	h.expectScreen(screenChecks)
	if !h.m.checks.canContinue() {
		t.Fatalf("checks should pass on the demo host:\n%s", h.view())
	}
	for _, r := range h.m.checks.rows {
		if r.check.ID == steps.CheckIDServer && r.check.Status != steps.CheckOK {
			t.Errorf("server check = %v (%s)", r.check.Status, r.check.Detail)
		}
	}

	h.press("enter")
	h.expectScreen(screenConfigure)
	if got := h.m.form.server.Value(); got != demo.ServerURL {
		t.Errorf("server pre-fill = %q", got)
	}
	h.submitForm()
	h.expectScreen(screenReview)
	if len(h.m.plan) == 0 || h.m.reviewErr != "" {
		t.Fatalf("review: plan=%d err=%q", len(h.m.plan), h.m.reviewErr)
	}

	h.press("enter") // install; the harness pumps engine events to the end
	h.expectScreen(screenDone)
	if h.m.done.err != nil {
		t.Fatalf("install failed: %v", h.m.done.err)
	}
	if h.m.ExitCode() != ExitOK || h.m.done.result == nil || h.m.done.result.AssetID != demo.AssetID {
		t.Fatalf("exit=%d result=%+v", h.m.ExitCode(), h.m.done.result)
	}
	v := h.view()
	for _, want := range []string{"You're all set!", demo.Hostname, "Dashboard"} {
		if !strings.Contains(v, want) {
			t.Errorf("success view lacks %q:\n%s", want, v)
		}
	}
	// The full dashboard URL stays in the scrollback after exit.
	if !strings.Contains(ansi.Strip(h.m.finalSummary()), demo.AssetID) {
		t.Errorf("final summary lacks the dashboard URL: %q", h.m.finalSummary())
	}
	if strings.Contains(v, demo.Token) || strings.Contains(h.m.finalSummary(), demo.Token) {
		t.Error("the enrollment token leaked into the UI")
	}
	if h.m.crumbs.active != len(h.m.crumbLabels())-1 {
		t.Errorf("breadcrumb at %d", h.m.crumbs.active)
	}

	h.press("enter")
	if !h.quit {
		t.Fatal("enter on the success screen should quit")
	}
}

func TestFormValidationBlocksAndPasteFixes(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	sess.Options.Token = ""
	h := newHarness(t, sess, 100, 40)
	h.press("enter", "enter")
	h.expectScreen(screenConfigure)
	if h.m.form.focused() != fieldToken {
		t.Fatalf("focus should start on the missing token, got %d", h.m.form.focused())
	}

	h.submitForm()
	h.expectScreen(screenConfigure)
	if h.m.form.errs[fieldToken] == "" || h.m.form.focused() != fieldToken {
		t.Fatalf("submit with an empty token must fail on the token field: %+v", h.m.form.errs)
	}
	if !strings.Contains(h.view(), "✗") {
		t.Errorf("inline error not rendered:\n%s", h.view())
	}

	// Type a wrong value: error stays; it is masked on screen.
	for _, r := range "ide_bad" {
		h.press(string(r))
	}
	if h.m.form.errs[fieldToken] == "" {
		t.Error("an invalid token must keep the error")
	}
	if strings.Contains(h.view(), "ide_bad") {
		t.Error("the token must be masked by default")
	}
	h.press("ctrl+r")
	if !strings.Contains(h.view(), "ide_bad") {
		t.Error("ctrl+r should reveal the token")
	}
	h.press("ctrl+r")

	// Paste the right one.
	for range "ide_bad" {
		h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	h.send(tea.PasteMsg{Content: demo.Token})
	if msg := h.m.form.errs[fieldToken]; msg != "" {
		t.Fatalf("valid token still rejected: %s", msg)
	}
	h.submitForm()
	h.expectScreen(screenReview)
	if h.m.opts.Token.Reveal() != demo.Token {
		t.Error("form token not applied to the options")
	}
}

func TestToggleAndBackNavigation(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	h := newHarness(t, sess, 100, 40)
	h.press("enter", "enter")
	h.expectScreen(screenConfigure)
	// Walk to the Docker toggle and switch it on.
	for i := 0; i < 6 && h.m.form.focused() != fieldDocker; i++ {
		h.press("tab")
	}
	if h.m.form.focused() != fieldDocker {
		t.Skip("docker socket not available in this environment")
	}
	h.press("space")
	if !h.m.form.docker || !strings.Contains(h.view(), "root-equivalent") {
		t.Fatalf("docker toggle: %v\n%s", h.m.form.docker, h.view())
	}
	h.press("shift+tab")
	if h.m.form.focused() == fieldDocker {
		t.Error("shift+tab should move focus back")
	}
	h.submitForm()
	h.expectScreen(screenReview)
	if h.m.opts.Docker != steps.ChoiceYes {
		t.Errorf("docker choice = %v", h.m.opts.Docker)
	}
	h.press("esc")
	h.expectScreen(screenConfigure)
	if !h.m.form.docker {
		t.Error("going back must keep the form values")
	}
	h.press("esc")
	h.expectScreen(screenChecks)
	h.press("esc")
	h.expectScreen(screenWelcome)
}

func TestFailureThenRetry(t *testing.T) {
	sess := newTestSession(t, 60, "checksum", steps.Options{})
	h := newHarness(t, sess, 100, 40)
	h.press("enter", "enter")
	h.submitForm()
	h.press("enter")
	h.expectScreen(screenDone)
	if h.m.done.err == nil || h.m.ExitCode() != ExitFailed {
		t.Fatalf("expected a checksum failure, got err=%v exit=%d", h.m.done.err, h.m.ExitCode())
	}
	v := h.view()
	for _, want := range []string{"Installation failed", "Hint", "Download & verify agent"} {
		if !strings.Contains(v, want) {
			t.Errorf("failure view lacks %q:\n%s", want, v)
		}
	}
	if pb := h.m.View().ProgressBar; pb == nil || pb.State != tea.ProgressBarError {
		t.Error("terminal progress bar should show an error")
	}

	h.press("l")
	if !h.m.install.showLogs {
		t.Error("l should open the log viewer on failure")
	}
	h.press("r") // retry: the simulated corruption only happens once
	h.expectScreen(screenDone)
	if h.m.done.err != nil || h.m.ExitCode() != ExitOK {
		t.Fatalf("retry failed: %v", h.m.done.err)
	}
}

func TestBlockingCheckPreventsContinue(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	sess.Env.IsRoot = false
	h := newHarness(t, sess, 100, 40)
	h.press("enter")
	h.expectScreen(screenChecks)
	if h.m.checks.canContinue() {
		t.Fatal("non-root must block")
	}
	h.press("enter")
	h.expectScreen(screenChecks)
	if !strings.Contains(h.view(), "cannot run the agent yet") {
		t.Errorf("blocking message missing:\n%s", h.view())
	}
	h.press("q")
	if !h.quit || h.m.ExitCode() != ExitCanceled {
		t.Errorf("q should quit with %d, got quit=%v exit=%d", ExitCanceled, h.quit, h.m.ExitCode())
	}
}

func TestUninstallFlow(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{Uninstall: true})
	h := newHarness(t, sess, 100, 40)
	if got := len(h.m.crumbLabels()); got != 5 {
		t.Errorf("uninstall breadcrumb has %d steps", got)
	}
	h.press("enter", "enter")
	h.expectScreen(screenReview) // no configuration step
	if !strings.Contains(h.view(), "uninstall") {
		t.Errorf("review should offer to uninstall:\n%s", h.view())
	}
	h.press("enter")
	h.expectScreen(screenDone)
	if h.m.done.err != nil || h.m.done.result.Mode != steps.ModeUninstall {
		t.Fatalf("uninstall: err=%v result=%+v", h.m.done.err, h.m.done.result)
	}
	if !strings.Contains(h.view(), "Agent removed") {
		t.Errorf("uninstall success view:\n%s", h.view())
	}
}

func TestCtrlCQuitsBeforeInstall(t *testing.T) {
	sess := newTestSession(t, 60, "", steps.Options{})
	h := newHarness(t, sess, 100, 40)
	h.press("ctrl+c")
	if !h.quit || h.m.ExitCode() != ExitCanceled {
		t.Fatalf("ctrl+c: quit=%v exit=%d", h.quit, h.m.ExitCode())
	}
	if !strings.Contains(h.m.finalSummary(), "nothing was changed") {
		t.Errorf("summary after cancel: %q", h.m.finalSummary())
	}
}

func TestCtrlCCancelsRunningInstall(t *testing.T) {
	sess := newTestSession(t, 1, "", steps.Options{}) // real pace: still running
	sess.Animations = false
	m := New(context.Background(), sess, WithSize(100, 40))
	t.Cleanup(func() { m.run.stop(10 * time.Second) })
	m.screen = screenReview
	m.prepareReview()
	_, cmd := m.Update(press("enter"))
	if m.screen != screenInstall || m.run == nil {
		t.Fatalf("install did not start (screen %d)", m.screen)
	}
	_ = cmd // events are not pumped: the engine stays mid-run

	m.Update(press("ctrl+c"))
	if !m.install.cancelling {
		t.Fatal("first ctrl+c should cancel the run")
	}
	if !strings.Contains(m.render(), "Cancelling") {
		t.Error("cancelling state not shown")
	}
	_, cmd = m.Update(press("ctrl+c"))
	if msgs := collect(t, cmd); len(msgs) == 0 || m.ExitCode() != ExitCanceled {
		t.Fatalf("second ctrl+c should quit, got %v exit=%d", msgs, m.ExitCode())
	}
}
