package plain

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/installer/demo"
	"github.com/infradash/infradash/internal/installer/session"
	"github.com/infradash/infradash/internal/installer/steps"
)

func feed(r *Renderer, events ...steps.Event) {
	for _, e := range events {
		r.Emit(e)
	}
}

func TestRendererLines(t *testing.T) {
	var buf bytes.Buffer
	r := NewRenderer(&buf, false, false)
	feed(r,
		steps.PlanReady{Steps: []steps.StepInfo{{ID: "dl", Title: "Download & verify agent"}, {ID: "docker", Title: "Docker access"}, {ID: "enroll", Title: "Enroll with server"}}},
		steps.StepStarted{Step: steps.StepInfo{ID: "dl", Title: "Download & verify agent"}},
		steps.StepProgress{ID: "dl", Fraction: 0.1, Transfer: &steps.Transfer{Done: 1_000_000, Total: 10_000_000, BytesPerSec: 5_000_000, ETA: 2 * time.Second}},
		steps.StepProgress{ID: "dl", Fraction: 0.12, Transfer: &steps.Transfer{Done: 1_200_000, Total: 10_000_000, BytesPerSec: 5_000_000}},
		steps.StepProgress{ID: "dl", Fraction: 0.6, Transfer: &steps.Transfer{Done: 6_000_000, Total: 10_000_000, BytesPerSec: 5_000_000}},
		steps.StepDone{ID: "dl", Message: "sha256 abc… verified", Elapsed: 2100 * time.Millisecond},
		steps.StepDone{ID: "docker", Skipped: true, Message: "Docker not detected"},
		steps.StepStarted{Step: steps.StepInfo{ID: "enroll", Title: "Enroll with server"}},
		steps.StepLog{ID: "enroll", Line: "enrolling with https://x"},
		steps.StepWarning{ID: "enroll", Message: "careful"},
		steps.StepFailed{ID: "enroll", Err: errors.New("the server rejected the enrollment token"), Hint: "new token"},
	)
	out := buf.String()
	for _, want := range []string{
		"→ Download & verify agent",
		"⇣ 6.0 MB / 10.0 MB  60%  5.0 MB/s",
		"✔ Download & verify agent · sha256 abc… verified (2.1s)",
		"○ Docker access · skipped · Docker not detected",
		"! careful",
		"✖ Enroll with server · the server rejected the enrollment token",
		"    enrolling with https://x",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	// Non-live mode prints only quarter changes: the 12% update is dropped.
	if strings.Contains(out, "1.2 MB") {
		t.Errorf("non-live mode printed a sub-quarter update:\n%s", out)
	}
	if strings.Contains(out, "\x1b[") || strings.Contains(out, "\r") {
		t.Errorf("colourless/non-live output contains control sequences: %q", out)
	}
}

func TestRendererLiveAndColor(t *testing.T) {
	var buf bytes.Buffer
	r := NewRenderer(&buf, true, true)
	feed(r,
		steps.PlanReady{Steps: []steps.StepInfo{{ID: "dl", Title: "Download"}}},
		steps.StepStarted{Step: steps.StepInfo{ID: "dl", Title: "Download"}},
		steps.StepProgress{ID: "dl", Transfer: &steps.Transfer{Done: 10, Total: 100}},
		steps.StepDone{ID: "dl"},
	)
	out := buf.String()
	if !strings.Contains(out, clearLine) || !strings.Contains(out, "\x1b[32m✔") {
		t.Errorf("live/colour output missing control sequences: %q", out)
	}
}

func TestRunDemoPlain(t *testing.T) {
	d, err := demo.New(demo.Config{Speed: 200})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	sess := &session.Session{
		Options: demo.Options(steps.Options{}),
		System:  d.System, Paths: d.Paths, Version: "1.4.2", Demo: true,
	}
	sess.Redetect(context.Background())
	var buf bytes.Buffer
	if err := Run(context.Background(), sess, Config{Out: &buf}); err != nil {
		t.Fatalf("plain demo run failed: %v\n%s", err, buf.String())
	}
	out := buf.String()
	for _, want := range []string{"InfraDash agent installer v1.4.2", "Docker detected: access not granted", "✔ Verify first report", "Dashboard  https://dash.example.com/assets/"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, demo.Token) {
		t.Error("token printed")
	}
}

func TestResolveOptionsPrompts(t *testing.T) {
	d, err := demo.New(demo.Config{Speed: 200})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	sess := &session.Session{System: d.System, Paths: d.Paths, Interactive: true}
	sess.Redetect(context.Background())
	var out bytes.Buffer
	in := strings.NewReader("ftp://nope\nhttps://dash.example.com\n" + demo.Token + "\ny\n")
	p := NewPrompter(in, &out, false)
	opts, err := resolveOptions(sess, p, NewRenderer(&out, false, false))
	if err != nil {
		t.Fatal(err)
	}
	if opts.ServerURL != "https://dash.example.com" || opts.Token.Reveal() != demo.Token {
		t.Errorf("unexpected options: %+v", opts)
	}
	if sess.Env.Docker.Socket && opts.Docker != steps.ChoiceYes {
		t.Errorf("docker answer ignored: %v", opts.Docker)
	}
	if !strings.Contains(out.String(), "unsupported scheme") {
		t.Errorf("invalid URL not reported:\n%s", out.String())
	}

	sess.Options = steps.Options{Uninstall: true}
	if _, err := resolveOptions(sess, NewPrompter(strings.NewReader("n\n"), &out, false), NewRenderer(&out, false, false)); !errors.Is(err, ErrAborted) {
		t.Errorf("declined uninstall should abort, got %v", err)
	}
}
