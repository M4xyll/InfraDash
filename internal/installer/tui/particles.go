package tui

import (
	"image/color"
	"math"
	"math/rand/v2"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/harmonica"
	uv "github.com/charmbracelet/ultraviolet"
)

// Celebration tuning (cells, seconds). Cells are about twice as tall as
// they are wide, so horizontal speeds are doubled to look round.
const (
	burstCount    = 72
	burstGravity  = 22.0
	burstDuration = 2.1
)

var sparkGlyphs = []string{"✦", "✧", "⋆", "·"}

type particle struct {
	p     *harmonica.Projectile
	life  float64 // seconds this particle lives
	color color.Color
}

// burst is a one-shot firework of sparkles driven by Harmonica projectiles.
type burst struct {
	parts []particle
	age   float64
}

func newBurst(x, y float64, palette []color.Color, rng *rand.Rand) *burst {
	b := &burst{}
	acc := harmonica.Vector{Y: burstGravity}
	for range burstCount {
		// Mostly upwards, fanned out to both sides.
		angle := -math.Pi/2 + (rng.Float64()-0.5)*math.Pi*1.15
		speed := 9 + rng.Float64()*15
		vel := harmonica.Vector{X: math.Cos(angle) * speed * 2.1, Y: math.Sin(angle) * speed}
		pos := harmonica.Point{X: x + (rng.Float64()-0.5)*4, Y: y}
		b.parts = append(b.parts, particle{
			p:     harmonica.NewProjectile(harmonica.FPS(fps), pos, vel, acc),
			life:  1.1 + rng.Float64()*(burstDuration-1.1),
			color: palette[rng.IntN(len(palette))],
		})
	}
	return b
}

// step advances the simulation by one frame.
func (b *burst) step() {
	b.age += 1.0 / fps
	for i := range b.parts {
		if b.age < b.parts[i].life {
			b.parts[i].p.Update()
		}
	}
}

func (b *burst) alive() bool { return b != nil && b.age < burstDuration }

// overlay draws live particles onto blank cells of the rendered screen, so
// sparkles fly around the card without ever hiding text.
func (b *burst) overlay(screen string, width, height int, fade color.Color) string {
	if !b.alive() {
		return screen
	}
	canvas := lipgloss.NewCanvas(width, height)
	canvas.Compose(lipgloss.NewLayer(screen))
	for _, pt := range b.parts {
		if b.age >= pt.life {
			continue
		}
		pos := pt.p.Position()
		x, y := int(math.Round(pos.X)), int(math.Round(pos.Y))
		if x < 0 || y < 0 || x >= width || y >= height {
			continue
		}
		if cell := canvas.CellAt(x, y); cell != nil && cell.Content != " " && cell.Content != "" {
			continue
		}
		progress := b.age / pt.life
		glyph := sparkGlyphs[min(len(sparkGlyphs)-1, int(progress*float64(len(sparkGlyphs))))]
		c := lerpColor(pt.color, fade, math.Pow(progress, 2))
		canvas.SetCell(x, y, &uv.Cell{Content: glyph, Width: 1, Style: uv.Style{Fg: c}})
	}
	return canvas.Render()
}
