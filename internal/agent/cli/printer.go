package cli

import (
	"fmt"
	"io"
	"strings"
)

// ANSI styles, used only when the output is a color terminal.
const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
)

// printer writes aligned, optionally colored human output.
type printer struct {
	w     io.Writer
	color bool
}

func (p printer) style(code, s string) string {
	if !p.color {
		return s
	}
	return code + s + ansiReset
}

// heading prints a section title.
func (p printer) heading(title string) {
	fmt.Fprintf(p.w, "\n%s\n", p.style(ansiBold+ansiCyan, title))
}

// field prints "  label   value" with an aligned label column.
func (p printer) field(label, value string) {
	fmt.Fprintf(p.w, "  %s %s\n", p.style(ansiDim, fmt.Sprintf("%-13s", label)), value)
}

// ok, warn, fail and skip print a status line with a marker.
func (p printer) ok(format string, a ...any) {
	fmt.Fprintf(p.w, "  %s %s\n", p.style(ansiGreen, "✔"), fmt.Sprintf(format, a...))
}

func (p printer) warn(format string, a ...any) {
	fmt.Fprintf(p.w, "  %s %s\n", p.style(ansiYellow, "!"), fmt.Sprintf(format, a...))
}

func (p printer) fail(format string, a ...any) {
	fmt.Fprintf(p.w, "  %s %s\n", p.style(ansiRed, "✖"), fmt.Sprintf(format, a...))
}

func (p printer) skip(format string, a ...any) {
	fmt.Fprintf(p.w, "  %s %s\n", p.style(ansiDim, "–"), p.style(ansiDim, fmt.Sprintf(format, a...)))
}

// lines prints every line of a multi-line error with the fail marker.
func (p printer) failLines(prefix string, err error) {
	for _, line := range strings.Split(err.Error(), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			p.fail("%s%s", prefix, line)
		}
	}
}
