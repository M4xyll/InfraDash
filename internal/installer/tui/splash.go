package tui

import (
	"image/color"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/infradash/infradash/internal/installer/format"
)

// Splash timeline: a light sweep reveals the wordmark, the tagline springs
// in (letter-spacing collapses while it fades up), then the welcome card.
const (
	sweepDuration  = 850 * time.Millisecond
	taglineDelay   = 480 * time.Millisecond
	splashDuration = 1500 * time.Millisecond
	sweepBand      = 7.0 // width in cells of the bright leading edge
	sweepSlant     = 2.0 // cells of horizontal offset per row (diagonal sweep)
	taglineSpacing = 3.0 // extra cells between letters at the start
)

const tagline = "Your infrastructure, at a glance."

type splashState struct {
	start   time.Time
	tagline spring // 0 → 1
	started bool   // tagline animation launched
}

func newSplash(now time.Time) splashState {
	return splashState{start: now, tagline: newSpring(7, 0.55, 0)}
}

// advance updates the splash; it returns true when the splash is over.
func (s *splashState) advance(now time.Time) bool {
	elapsed := now.Sub(s.start)
	if !s.started && elapsed >= taglineDelay {
		s.started = true
		s.tagline.to(1)
	}
	s.tagline.step()
	// The tagline spring is visually at rest well before it is numerically
	// settled: leave on time rather than waiting for the last micro-wobble.
	return elapsed >= splashDuration
}

func (m *Model) splashView() string {
	t := m.theme
	elapsed := m.now().Sub(m.splash.start)
	if m.width < wordmarkWidth+4 {
		return m.compactSplash()
	}
	front := easeOutCubic(float64(elapsed)/float64(sweepDuration))*(float64(wordmarkWidth)+sweepBand+4*sweepSlant) - sweepBand/2
	lines := make([]string, 0, 8)
	for y, line := range wordmark {
		lines = append(lines, m.sweepLine([]rune(line), front-float64(y)*sweepSlant))
	}

	p := clamp01(m.splash.tagline.pos)
	spacing := int(math.Round(math.Max(0, (1-m.splash.tagline.pos)*taglineSpacing)))
	tag := lipgloss.NewStyle().Foreground(lerpColor(t.surface, t.text, p)).Render(spread(tagline, spacing))
	sub := lipgloss.NewStyle().Foreground(lerpColor(t.surface, t.subtle, p)).
		Render("agent installer  ·  " + format.Version(m.sess.Version))
	if !m.splash.started {
		tag, sub = "", ""
	}
	lines = append(lines, "", tag, sub, "", "", t.subtleS.Foreground(t.faint).Render("press any key to skip"))
	return lipgloss.JoinVertical(lipgloss.Center, lines...)
}

// sweepLine renders one wordmark row with the reveal front at column front.
func (m *Model) sweepLine(cells []rune, front float64) string {
	t := m.theme
	var b strings.Builder
	for x, r := range cells {
		dist := front - float64(x)
		if dist < 0 || r == ' ' {
			b.WriteRune(' ')
			continue
		}
		if t.colorless() {
			b.WriteRune(r)
			continue
		}
		var c color.Color
		if t.rich() {
			c = t.accent(float64(x) / float64(len(cells)-1))
		} else {
			c = t.gradient[2]
		}
		if dist < sweepBand {
			// Bright leading edge fading into the brand colour.
			c = lerpColor(t.white, c, easeOutCubic(dist/sweepBand))
		}
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render(string(r)))
	}
	return b.String()
}

func (m *Model) compactSplash() string {
	t := m.theme
	mark := gradientText(compactWordmark, t.gradient, true)
	return lipgloss.JoinVertical(lipgloss.Center, mark, "", t.mutedS.Render(tagline))
}

// spread inserts n spaces between letters (tracking).
func spread(s string, n int) string {
	if n <= 0 {
		return s
	}
	gap := strings.Repeat(" ", n)
	runes := []rune(s)
	parts := make([]string, len(runes))
	for i, r := range runes {
		parts[i] = string(r)
	}
	return strings.Join(parts, gap)
}
