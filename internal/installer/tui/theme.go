package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// theme holds the palette and derived styles. It adapts to the terminal
// background (dark/light) and colour profile; Bubble Tea downsamples the
// true-colour values for 256/16-colour terminals, and the few effects that
// would band badly on 16 colours (gradient sweeps) check [theme.rich].
type theme struct {
	profile colorprofile.Profile
	dark    bool

	gradient []color.Color // brand gradient, left to right
	text     color.Color
	muted    color.Color
	subtle   color.Color
	faint    color.Color
	surface  color.Color
	success  color.Color
	warning  color.Color
	danger   color.Color
	info     color.Color
	white    color.Color

	title     lipgloss.Style
	body      lipgloss.Style
	mutedS    lipgloss.Style
	subtleS   lipgloss.Style
	accentS   lipgloss.Style
	successS  lipgloss.Style
	warningS  lipgloss.Style
	dangerS   lipgloss.Style
	keyS      lipgloss.Style
	badge     lipgloss.Style
	demoBadge lipgloss.Style
}

func newTheme(profile colorprofile.Profile, dark bool) theme {
	t := theme{profile: profile, dark: dark}
	if dark {
		t.gradient = hexes("#A78BFA", "#818CF8", "#38BDF8", "#2DD4BF", "#34D399")
		t.text, t.muted, t.subtle = lipgloss.Color("#E7E9F0"), lipgloss.Color("#A1A7BB"), lipgloss.Color("#6E7489")
		t.faint, t.surface = lipgloss.Color("#3A3F51"), lipgloss.Color("#1F2230")
		t.success, t.warning, t.danger, t.info = lipgloss.Color("#34D399"), lipgloss.Color("#FBBF24"), lipgloss.Color("#F87171"), lipgloss.Color("#60A5FA")
		t.white = lipgloss.Color("#FFFFFF")
	} else {
		t.gradient = hexes("#7C3AED", "#4F46E5", "#0284C7", "#0D9488", "#059669")
		t.text, t.muted, t.subtle = lipgloss.Color("#1E2130"), lipgloss.Color("#525870"), lipgloss.Color("#868CA0")
		t.faint, t.surface = lipgloss.Color("#CDD1DC"), lipgloss.Color("#EEF0F5")
		t.success, t.warning, t.danger, t.info = lipgloss.Color("#059669"), lipgloss.Color("#B45309"), lipgloss.Color("#DC2626"), lipgloss.Color("#2563EB")
		t.white = lipgloss.Color("#000000")
	}
	t.title = lipgloss.NewStyle().Foreground(t.text).Bold(true)
	t.body = lipgloss.NewStyle().Foreground(t.text)
	t.mutedS = lipgloss.NewStyle().Foreground(t.muted)
	t.subtleS = lipgloss.NewStyle().Foreground(t.subtle)
	t.accentS = lipgloss.NewStyle().Foreground(t.gradient[1]).Bold(true)
	t.successS = lipgloss.NewStyle().Foreground(t.success)
	t.warningS = lipgloss.NewStyle().Foreground(t.warning)
	t.dangerS = lipgloss.NewStyle().Foreground(t.danger)
	t.keyS = lipgloss.NewStyle().Foreground(t.muted).Bold(true)
	t.badge = lipgloss.NewStyle().Foreground(t.surface).Background(t.gradient[3]).Bold(true).Padding(0, 1)
	t.demoBadge = lipgloss.NewStyle().Foreground(t.surface).Background(t.warning).Bold(true).Padding(0, 1)
	return t
}

// rich reports whether smooth gradients render well (256 colours or more).
func (t theme) rich() bool {
	return t.profile >= colorprofile.ANSI256 || t.profile == colorprofile.Unknown
}

// colorless reports whether the terminal shows no colours at all.
func (t theme) colorless() bool {
	return t.profile == colorprofile.ASCII || t.profile == colorprofile.NoTTY
}

// accent returns a colour from the brand gradient at position f ∈ [0,1].
func (t theme) accent(f float64) color.Color { return gradientAt(t.gradient, f) }

func hexes(values ...string) []color.Color {
	out := make([]color.Color, len(values))
	for i, v := range values {
		out[i] = lipgloss.Color(v)
	}
	return out
}
