package steps

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
)

// Config assembles an [Engine].
type Config struct {
	Options Options
	System  *System
	// Env is the detected environment; when nil the engine runs Detect.
	Env *Environment
	// Paths overrides the production layout (tests); zero means default.
	Paths *Paths
	Sink  Sink
}

// Engine runs a flow (install, uninstall, purge token) and reports events.
type Engine struct {
	ctx   *Context
	steps []Step
}

// NewEngine validates the configuration and builds the step plan.
func NewEngine(ctx context.Context, cfg Config) (*Engine, error) {
	if cfg.System == nil {
		return nil, errors.New("steps: System is required")
	}
	paths := DefaultPaths()
	if cfg.Paths != nil {
		paths = *cfg.Paths
	}
	opts := cfg.Options.Normalized()
	env := cfg.Env
	if env == nil {
		env = Detect(ctx, cfg.System, paths)
	}
	c := &Context{
		Options:  opts,
		Env:      env,
		Sys:      cfg.System,
		Paths:    paths,
		redactor: NewRedactor(opts.Token.Reveal()),
		sink:     cfg.Sink,
	}
	c.Result.Mode = opts.Mode()
	if opts.Mode() == ModeInstall {
		if err := opts.Validate(c.NeedsEnrollment()); err != nil {
			return nil, err
		}
	}
	return &Engine{ctx: c, steps: planFor(opts.Mode())}, nil
}

// Context exposes the run context (read-only use by UIs and tests).
func (e *Engine) Context() *Context { return e.ctx }

// Plan describes the steps that will run, with best-effort skip predictions
// and plain-language descriptions for review screens.
func (e *Engine) Plan() []StepInfo {
	out := make([]StepInfo, 0, len(e.steps))
	for _, s := range e.steps {
		out = append(out, s.info(e.ctx))
	}
	return out
}

// Run executes the plan. It always emits [RunFinished] last. The returned
// error carries a hint (see [HintOf]) and is already redacted.
func (e *Engine) Run(ctx context.Context) (*Result, error) {
	c := e.ctx
	c.emit(PlanReady{Mode: c.Options.Mode(), Steps: e.Plan()})
	defer e.cleanup()

	for _, s := range e.steps {
		c.current = s.ID
		start := c.Sys.Clock.Now()
		if s.Skip != nil && s.Skip(c) {
			msg := ""
			if s.SkipMessage != nil {
				msg = s.SkipMessage(c)
			}
			c.emit(StepDone{ID: s.ID, Skipped: true, Message: msg})
			continue
		}
		c.emit(StepStarted{Step: s.info(c), At: start})
		msg, err := e.runStep(ctx, s)
		elapsed := c.Sys.Clock.Now().Sub(start)
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			err = c.redactor.RedactError(classify(ctx, err))
			c.emit(StepFailed{ID: s.ID, Err: err, Hint: HintOf(err), Elapsed: elapsed})
			c.emit(RunFinished{Err: err})
			return nil, err
		}
		c.emit(StepDone{ID: s.ID, Message: msg, Elapsed: elapsed})
	}
	res := c.Result
	c.emit(RunFinished{Result: &res})
	return &res, nil
}

// runStep runs one step, converting panics into errors so a bug can never
// leave the terminal in raw mode or the host half-configured silently.
func (e *Engine) runStep(ctx context.Context, s Step) (msg string, err error) {
	defer func() {
		if r := recover(); r != nil {
			e.ctx.Logf("panic: %v\n%s", r, debug.Stack())
			err = WithHint(fmt.Errorf("internal error in step %q: %v", s.ID, r),
				"This is a bug in the installer. Please report it with the log file.")
		}
	}()
	e.ctx.note = ""
	err = s.Run(ctx, e.ctx)
	return e.ctx.note, err
}

// cleanup removes leftovers (unverified or uninstalled downloads).
func (e *Engine) cleanup() {
	if p := e.ctx.DownloadPath; p != "" {
		_ = e.ctx.Sys.FS.Remove(p)
		e.ctx.DownloadPath = ""
	}
}
