package plain

import (
	"context"
	"errors"
	"io"

	"github.com/infradash/infradash/internal/installer/session"
	"github.com/infradash/infradash/internal/installer/steps"
)

// ErrAborted is returned when the user declines a confirmation.
var ErrAborted = errors.New("aborted by user")

// Config wires the plain UI to its terminal.
type Config struct {
	Out   io.Writer
	In    io.Reader // nil when nobody can answer prompts
	Color bool
	Live  bool // in-place progress lines (stdout is a terminal)
}

// Run executes the session with line-based output and returns the run error.
func Run(ctx context.Context, sess *session.Session, cfg Config) error {
	r := NewRenderer(cfg.Out, cfg.Color, cfg.Live)
	r.Header(sess)
	r.Checks(steps.LocalChecks(sess.Env, sess.Options))

	var prompter *Prompter
	if cfg.In != nil && sess.Interactive && !sess.Options.Yes {
		prompter = NewPrompter(cfg.In, cfg.Out, cfg.Color)
	}
	opts, err := resolveOptions(sess, prompter, r)
	if err != nil {
		if !errors.Is(err, ErrAborted) {
			r.Failure(err, "")
		}
		return err
	}

	eng, err := sess.NewEngine(ctx, opts, r)
	if err != nil {
		r.Failure(validationError(err), "")
		return err
	}
	res, err := eng.Run(ctx)
	if err != nil {
		r.Failure(err, sess.LogPathOrHint())
		return err
	}
	r.Summary(res, res.Warnings)
	return nil
}

// resolveOptions fills in missing values: prompts when a user is present,
// safe defaults otherwise (Docker access is never granted implicitly).
func resolveOptions(sess *session.Session, p *Prompter, r *Renderer) (steps.Options, error) {
	opts := sess.Options.Normalized()
	switch opts.Mode() {
	case steps.ModeUninstall, steps.ModePurgeToken:
		if p != nil {
			q := "Remove the InfraDash agent from this host?"
			if opts.Mode() == steps.ModePurgeToken {
				q = "Delete the Proxmox API token " + steps.ProxmoxTokenID + "?"
			}
			ok, err := p.Confirm(q, false)
			if err != nil {
				return opts, err
			}
			if !ok {
				r.Printf("Nothing was changed.")
				return opts, ErrAborted
			}
		}
		return opts, nil
	}

	if opts.ServerURL == "" {
		opts.ServerURL = sess.DefaultServerURL()
	}
	if opts.ServerURL == "" && p != nil {
		v, err := p.Ask("InfraDash server URL", "", func(s string) error { return steps.ValidateServerURL(s, opts.InsecureHTTP) })
		if err != nil {
			return opts, err
		}
		opts.ServerURL = v
	}
	if sess.NeedsToken() && opts.Token.IsZero() && p != nil {
		v, err := p.AskSecret("Enrollment token", steps.ValidateEnrollToken)
		if err != nil {
			return opts, err
		}
		opts.Token = steps.Secret(v)
	}
	if opts.Docker == steps.ChoiceAsk {
		opts.Docker = steps.ChoiceNo
		if sess.Env.Docker.Socket {
			if p != nil {
				r.Printf("  %s %s", r.st.yellow(markWarn), r.st.yellow(steps.DockerWarning))
				ok, err := p.Confirm("Grant the agent access to Docker to inventory containers?", false)
				if err != nil {
					return opts, err
				}
				if ok {
					opts.Docker = steps.ChoiceYes
				}
			} else {
				r.Printf("  %s Docker detected: access not granted (pass --docker yes to inventory containers).", r.st.dim(markInfo))
			}
		}
	}
	return opts, nil
}

// validationError turns option errors into one readable error with a hint.
func validationError(err error) error {
	fes := steps.FieldErrors(err)
	if len(fes) == 0 {
		return err
	}
	msg := fes[0].Error()
	for _, fe := range fes[1:] {
		msg += "; " + fe.Error()
	}
	return steps.WithHint(errors.New(msg),
		"Use the install command shown by the dashboard (Agents → Add agent), or see --help.")
}
