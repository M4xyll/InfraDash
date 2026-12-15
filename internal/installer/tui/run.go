package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/infradash/infradash/internal/installer/session"
)

// Run starts the full-screen installer and returns the process exit code.
// in/out may be nil to use the process's standard streams (Bubble Tea opens
// /dev/tty itself when stdin is a pipe, e.g. "curl … | sudo bash").
func Run(ctx context.Context, sess *session.Session, in io.Reader, out io.Writer) (int, error) {
	if out == nil {
		out = os.Stdout
	}
	m := New(ctx, sess)
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithOutput(out)}
	if in != nil {
		opts = append(opts, tea.WithInput(in))
	}
	_, err := tea.NewProgram(m, opts...).Run()

	// Whatever happened (quit, SIGTERM, panic), never leave the engine
	// running in the background: cancel it and let it clean up.
	m.run.stop(10 * time.Second)

	if summary := m.finalSummary(); summary != "" {
		_, _ = lipgloss.Fprintln(out, summary)
	}
	switch {
	case err == nil:
		return m.ExitCode(), nil
	case errors.Is(err, tea.ErrInterrupted), errors.Is(err, tea.ErrProgramKilled), errors.Is(err, context.Canceled):
		return ExitCanceled, nil
	default:
		return ExitFailed, err
	}
}
