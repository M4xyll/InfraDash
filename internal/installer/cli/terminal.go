package cli

import (
	"os"

	"golang.org/x/term"
)

// terminal describes the streams the installer runs on.
type terminal struct {
	stdoutTTY bool
	stdinTTY  bool
	ttyIn     *os.File // /dev/tty when stdin is a pipe (curl | bash), else nil
	dumb      bool     // TERM=dumb
	noColor   bool     // NO_COLOR set (https://no-color.org: any non-empty value)
}

func detectTerminal(getenv func(string) string) terminal {
	t := terminal{
		stdoutTTY: term.IsTerminal(int(os.Stdout.Fd())),
		stdinTTY:  term.IsTerminal(int(os.Stdin.Fd())),
		dumb:      getenv("TERM") == "dumb",
		noColor:   getenv("NO_COLOR") != "",
	}
	if !t.stdinTTY {
		if f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
			if term.IsTerminal(int(f.Fd())) {
				t.ttyIn = f
			} else {
				_ = f.Close()
			}
		}
	}
	return t
}

// interactive reports whether a human can answer questions.
func (t terminal) interactive() bool { return t.stdinTTY || t.ttyIn != nil }

// input returns the stream to read answers from (nil when none).
func (t terminal) input() *os.File {
	if t.stdinTTY {
		return os.Stdin
	}
	return t.ttyIn
}

func (t terminal) close() {
	if t.ttyIn != nil {
		_ = t.ttyIn.Close()
	}
}

// usePlain decides between the full-screen UI and plain lines
// (agent-protocol.md §8: non-TTY, TERM=dumb, NO_COLOR, --plain; and --yes,
// which by definition is unattended).
func usePlain(f Flags, t terminal) bool {
	return f.Plain || f.Options.Yes || !t.stdoutTTY || t.dumb || t.noColor || !t.interactive()
}
