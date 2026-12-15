// Package plain renders the installation engine as simple lines of text, for
// non-interactive use (pipes, CI, TERM=dumb, NO_COLOR, --plain, --yes).
package plain

// style applies 16-colour ANSI attributes, or nothing when colour is off.
// Plain mode deliberately sticks to the 16 basic colours: they render
// everywhere, including CI log viewers.
type style struct{ on bool }

func (s style) sgr(code, text string) string {
	if !s.on || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s style) bold(t string) string   { return s.sgr("1", t) }
func (s style) dim(t string) string    { return s.sgr("2", t) }
func (s style) red(t string) string    { return s.sgr("31", t) }
func (s style) green(t string) string  { return s.sgr("32", t) }
func (s style) yellow(t string) string { return s.sgr("33", t) }
func (s style) cyan(t string) string   { return s.sgr("36", t) }
func (s style) accent(t string) string { return s.sgr("1;35", t) }

// Markers shared by every line.
const (
	markOK    = "✔"
	markFail  = "✖"
	markWarn  = "!"
	markStep  = "→"
	markSkip  = "○"
	markInfo  = "·"
	clearLine = "\r\x1b[2K"
)
