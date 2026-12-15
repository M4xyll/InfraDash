package plain

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// ErrNoInput is returned when a prompt is needed but the input is closed.
var ErrNoInput = errors.New("no input available to answer the prompt")

// Prompter asks questions on a line-based terminal.
type Prompter struct {
	in  *bufio.Reader
	raw io.Reader
	out io.Writer
	st  style
}

// NewPrompter reads answers from in and writes questions to out.
func NewPrompter(in io.Reader, out io.Writer, color bool) *Prompter {
	return &Prompter{in: bufio.NewReader(in), raw: in, out: out, st: style{on: color}}
}

func (p *Prompter) readLine() (string, error) {
	line, err := p.in.ReadString('\n')
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		if errors.Is(err, io.EOF) {
			return "", ErrNoInput
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// Ask prompts for a value, returning def on an empty answer. validate, when
// non-nil, re-prompts until it accepts the value.
func (p *Prompter) Ask(label, def string, validate func(string) error) (string, error) {
	for {
		suffix := ""
		if def != "" {
			suffix = p.st.dim(" [" + def + "]")
		}
		fmt.Fprintf(p.out, "%s %s%s: ", p.st.cyan("?"), p.st.bold(label), suffix)
		v, err := p.readLine()
		if err != nil {
			return "", err
		}
		if v == "" {
			v = def
		}
		if validate == nil {
			return v, nil
		}
		if verr := validate(v); verr != nil {
			fmt.Fprintf(p.out, "  %s %s\n", p.st.red(markFail), verr)
			continue
		}
		return v, nil
	}
}

// AskSecret prompts without echo when the input is a terminal.
func (p *Prompter) AskSecret(label string, validate func(string) error) (string, error) {
	f, isFile := p.raw.(*os.File)
	if !isFile || !term.IsTerminal(int(f.Fd())) || p.in.Buffered() > 0 {
		return p.Ask(label, "", validate)
	}
	for {
		fmt.Fprintf(p.out, "%s %s %s: ", p.st.cyan("?"), p.st.bold(label), p.st.dim("(input hidden)"))
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(p.out)
		if err != nil {
			return "", err
		}
		v := strings.TrimSpace(string(b))
		if validate == nil {
			return v, nil
		}
		if verr := validate(v); verr != nil {
			fmt.Fprintf(p.out, "  %s %s\n", p.st.red(markFail), verr)
			continue
		}
		return v, nil
	}
}

// Confirm asks a yes/no question.
func (p *Prompter) Confirm(question string, def bool) (bool, error) {
	hint := "y/N"
	if def {
		hint = "Y/n"
	}
	for {
		fmt.Fprintf(p.out, "%s %s %s ", p.st.cyan("?"), question, p.st.dim("["+hint+"]"))
		v, err := p.readLine()
		if err != nil {
			return false, err
		}
		switch strings.ToLower(v) {
		case "":
			return def, nil
		case "y", "yes", "o", "oui":
			return true, nil
		case "n", "no", "non":
			return false, nil
		}
	}
}
