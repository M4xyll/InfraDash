package plain

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/infradash/infradash/internal/installer/format"
	"github.com/infradash/infradash/internal/installer/steps"
)

// failureLogLines is how many log lines are echoed under a failure.
const failureLogLines = 8

// Renderer prints engine events as lines. It implements [steps.Sink].
type Renderer struct {
	mu      sync.Mutex
	w       io.Writer
	st      style
	live    bool // rewrite the progress line in place (TTY only)
	onLive  bool // a live line is currently displayed
	tracker *steps.Tracker
	buckets map[steps.StepID]int
	lastMsg map[steps.StepID]string
}

// NewRenderer returns a renderer writing to w. color enables ANSI colours;
// live enables in-place progress updates (only meaningful on a terminal).
func NewRenderer(w io.Writer, color, live bool) *Renderer {
	return &Renderer{
		w: w, st: style{on: color}, live: live,
		tracker: steps.NewTracker(500),
		buckets: map[steps.StepID]int{},
		lastMsg: map[steps.StepID]string{},
	}
}

// Emit implements steps.Sink.
func (r *Renderer) Emit(e steps.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tracker.Apply(e)
	switch ev := e.(type) {
	case steps.StepStarted:
		r.line("%s %s", r.st.cyan(markStep), r.st.bold(ev.Step.Title))
	case steps.StepProgress:
		r.progress(ev)
	case steps.StepWarning:
		r.line("  %s %s", r.st.yellow(markWarn), r.st.yellow(ev.Message))
	case steps.StepDone:
		r.done(ev)
	case steps.StepFailed:
		r.failed(ev)
	}
}

func (r *Renderer) title(id steps.StepID) string {
	if s, ok := r.tracker.Step(id); ok {
		return s.Info.Title
	}
	return string(id)
}

func (r *Renderer) progress(ev steps.StepProgress) {
	if t := ev.Transfer; t != nil {
		text := "    ⇣ " + transferText(*t)
		if r.live {
			r.liveLine(text)
			return
		}
		// Without a terminal, print quarters only to keep logs readable.
		if b := int(t.Fraction() * 4); b > r.buckets[ev.ID] || (b == 0 && r.buckets[ev.ID] == 0 && t.Done == 0) {
			r.buckets[ev.ID] = b
			r.line("%s", text)
		}
		return
	}
	if ev.Message == "" || ev.Message == r.lastMsg[ev.ID] {
		return
	}
	r.lastMsg[ev.ID] = ev.Message
	if r.live {
		r.liveLine("    " + r.st.dim(ev.Message))
		return
	}
	r.line("    %s", r.st.dim(ev.Message))
}

func transferText(t steps.Transfer) string {
	parts := []string{format.Bytes(t.Done)}
	if t.Total > 0 {
		parts[0] += " / " + format.Bytes(t.Total)
		parts = append(parts, format.Percent(t.Fraction()))
	}
	parts = append(parts, format.Rate(t.BytesPerSec))
	if eta := format.ETA(t.ETA); eta != "" {
		parts = append(parts, "ETA "+eta)
	}
	return strings.Join(parts, "  ")
}

func (r *Renderer) done(ev steps.StepDone) {
	title := r.title(ev.ID)
	if ev.Skipped {
		msg := ""
		if ev.Message != "" {
			msg = " · " + ev.Message
		}
		r.line("%s %s", r.st.dim(markSkip), r.st.dim(title+" · skipped"+msg))
		return
	}
	msg := ""
	if ev.Message != "" {
		msg = " " + r.st.dim("· "+ev.Message)
	}
	r.line("%s %s%s %s", r.st.green(markOK), title, msg, r.st.dim("("+format.Duration(ev.Elapsed)+")"))
}

func (r *Renderer) failed(ev steps.StepFailed) {
	r.line("%s %s %s", r.st.red(markFail), r.st.bold(r.title(ev.ID)), r.st.red("· "+ev.Err.Error()))
	if ev.ID == steps.StepPreflight || ev.ID == steps.StepUninstallPreflight {
		return // the checklist above already shows every result
	}
	logs := r.tracker.Logs
	if len(logs) > failureLogLines {
		logs = logs[len(logs)-failureLogLines:]
	}
	for _, l := range logs {
		r.line("    %s", r.st.dim(l))
	}
}

// line prints a full line, first clearing any live progress line.
func (r *Renderer) line(format string, args ...any) {
	if r.onLive {
		fmt.Fprint(r.w, clearLine)
		r.onLive = false
	}
	fmt.Fprintf(r.w, format+"\n", args...)
}

func (r *Renderer) liveLine(text string) {
	fmt.Fprint(r.w, clearLine+text)
	r.onLive = true
}

// Printf prints a free-form line (used for headers, prompts, summaries).
func (r *Renderer) Printf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.line(format, args...)
}
