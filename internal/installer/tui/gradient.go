package tui

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// rgb is a colour in linear 0..1 floats for interpolation.
type rgb struct{ r, g, b float64 }

func toRGB(c color.Color) rgb {
	r, g, b, _ := c.RGBA()
	return rgb{float64(r) / 0xffff, float64(g) / 0xffff, float64(b) / 0xffff}
}

func (c rgb) color() color.Color {
	clamp := func(v float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return color.RGBA{R: clamp(c.r), G: clamp(c.g), B: clamp(c.b), A: 0xff}
}

// lerpColor blends a→b by t ∈ [0,1].
func lerpColor(a, b color.Color, t float64) color.Color {
	t = clamp01(t)
	x, y := toRGB(a), toRGB(b)
	return rgb{x.r + (y.r-x.r)*t, x.g + (y.g-x.g)*t, x.b + (y.b-x.b)*t}.color()
}

// gradientAt samples a multi-stop gradient at f ∈ [0,1].
func gradientAt(stops []color.Color, f float64) color.Color {
	if len(stops) == 0 {
		return color.White
	}
	if len(stops) == 1 {
		return stops[0]
	}
	f = clamp01(f) * float64(len(stops)-1)
	i := int(f)
	if i >= len(stops)-1 {
		return stops[len(stops)-1]
	}
	return lerpColor(stops[i], stops[i+1], f-float64(i))
}

// gradientText colours each rune of s along the gradient (bold optional).
func gradientText(s string, stops []color.Color, bold bool) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return ""
	}
	var b strings.Builder
	for i, r := range runes {
		f := 0.0
		if len(runes) > 1 {
			f = float64(i) / float64(len(runes)-1)
		}
		st := lipgloss.NewStyle().Foreground(gradientAt(stops, f)).Bold(bold)
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// easeOutCubic decelerates towards the end: fast reveal, soft landing.
func easeOutCubic(t float64) float64 {
	t = clamp01(t)
	return 1 - math.Pow(1-t, 3)
}
