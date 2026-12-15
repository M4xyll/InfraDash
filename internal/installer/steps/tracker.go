package steps

import "time"

// StepState is the lifecycle of a step as seen by a UI.
type StepState int

// Step states.
const (
	StatePending StepState = iota
	StateRunning
	StateDone
	StateSkipped
	StateFailed
)

// StepView is the render-ready state of one step.
type StepView struct {
	Info     StepInfo
	State    StepState
	Fraction float64 // -1 when indeterminate
	Message  string  // progress message while running, note when done
	Transfer *Transfer
	Warnings []string
	Err      error
	Hint     string
	Elapsed  time.Duration
}

// Tracker folds the event stream into render-ready state. Both UIs use it
// so the progress semantics (weights, skips, failures) are identical.
type Tracker struct {
	Mode     Mode
	Steps    []StepView
	Logs     []string
	Finished bool
	Result   *Result
	Err      error
	index    map[StepID]int
	maxLogs  int
}

// NewTracker returns an empty tracker keeping at most maxLogs log lines.
func NewTracker(maxLogs int) *Tracker {
	if maxLogs <= 0 {
		maxLogs = 2000
	}
	return &Tracker{index: map[StepID]int{}, maxLogs: maxLogs}
}

// Apply updates the state with one event.
func (t *Tracker) Apply(e Event) {
	switch ev := e.(type) {
	case PlanReady:
		t.Mode = ev.Mode
		t.Steps = make([]StepView, len(ev.Steps))
		t.index = make(map[StepID]int, len(ev.Steps))
		for i, s := range ev.Steps {
			t.Steps[i] = StepView{Info: s, Fraction: 0}
			t.index[s.ID] = i
		}
	case StepStarted:
		if s := t.step(ev.Step.ID); s != nil {
			s.State, s.Fraction, s.Message = StateRunning, 0, ""
		}
	case StepProgress:
		if s := t.step(ev.ID); s != nil {
			s.Fraction, s.Transfer = ev.Fraction, ev.Transfer
			if ev.Message != "" {
				s.Message = ev.Message
			}
		}
	case StepLog:
		t.addLog(ev.Line)
	case StepWarning:
		if s := t.step(ev.ID); s != nil {
			s.Warnings = append(s.Warnings, ev.Message)
		}
		t.addLog("warning: " + ev.Message)
	case StepDone:
		if s := t.step(ev.ID); s != nil {
			s.State, s.Fraction, s.Message, s.Elapsed = StateDone, 1, ev.Message, ev.Elapsed
			if ev.Skipped {
				s.State = StateSkipped
			}
		}
	case StepFailed:
		if s := t.step(ev.ID); s != nil {
			s.State, s.Err, s.Hint, s.Elapsed = StateFailed, ev.Err, ev.Hint, ev.Elapsed
		}
	case RunFinished:
		t.Finished, t.Result, t.Err = true, ev.Result, ev.Err
	}
}

func (t *Tracker) step(id StepID) *StepView {
	if i, ok := t.index[id]; ok {
		return &t.Steps[i]
	}
	return nil
}

// Step returns a copy of a step's state.
func (t *Tracker) Step(id StepID) (StepView, bool) {
	if s := t.step(id); s != nil {
		return *s, true
	}
	return StepView{}, false
}

func (t *Tracker) addLog(line string) {
	t.Logs = append(t.Logs, line)
	if over := len(t.Logs) - t.maxLogs; over > 0 {
		t.Logs = append(t.Logs[:0:0], t.Logs[over:]...)
	}
}

// Overall returns weighted completion in [0,1]. Indeterminate running steps
// count as half done so the bar keeps moving.
func (t *Tracker) Overall() float64 {
	var total, done float64
	for _, s := range t.Steps {
		w := s.Info.Weight
		if w <= 0 {
			w = 1
		}
		total += w
		switch s.State {
		case StateDone, StateSkipped:
			done += w
		case StateRunning:
			f := s.Fraction
			if f < 0 {
				f = 0.5
			}
			done += w * f
		}
	}
	if total == 0 {
		return 0
	}
	return done / total
}

// Current returns the running (or failed) step, if any.
func (t *Tracker) Current() (StepView, bool) {
	for _, s := range t.Steps {
		if s.State == StateRunning || s.State == StateFailed {
			return s, true
		}
	}
	return StepView{}, false
}

// Failed returns the failed step, if any.
func (t *Tracker) Failed() (StepView, bool) {
	for _, s := range t.Steps {
		if s.State == StateFailed {
			return s, true
		}
	}
	return StepView{}, false
}

// Warnings returns every warning emitted so far, in step order.
func (t *Tracker) Warnings() []string {
	var out []string
	for _, s := range t.Steps {
		out = append(out, s.Warnings...)
	}
	return out
}
