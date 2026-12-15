package tui

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

const crumbGap = 4

// breadcrumb is the step indicator. The active marker under the labels is
// a pill whose position and width follow springs, so it glides from one
// step to the next with a hint of overshoot.
type breadcrumb struct {
	labels []string
	active int
	x, w   spring
}

func newBreadcrumb(labels []string) breadcrumb {
	b := breadcrumb{labels: labels}
	b.x = newSpring(9, 0.62, 0)
	b.w = newSpring(9, 0.75, float64(len([]rune(labels[0]))))
	return b
}

// offsets returns the starting column of each label.
func (b *breadcrumb) offsets() []int {
	out := make([]int, len(b.labels))
	x := 0
	for i, l := range b.labels {
		out[i] = x
		x += len([]rune(l)) + crumbGap
	}
	return out
}

func (b *breadcrumb) totalWidth() int {
	offs := b.offsets()
	last := len(b.labels) - 1
	return offs[last] + len([]rune(b.labels[last]))
}

// setActive moves the marker to step i (animated unless snap).
func (b *breadcrumb) setActive(i int, snap bool) {
	if i < 0 || i >= len(b.labels) {
		return
	}
	b.active = i
	b.x.to(float64(b.offsets()[i]))
	b.w.to(float64(len([]rune(b.labels[i]))))
	if snap {
		b.x.snap()
		b.w.snap()
	}
}

func (b *breadcrumb) step() {
	b.x.step()
	b.w.step()
}

func (b *breadcrumb) settled() bool { return b.x.settled() && b.w.settled() }

// view renders the labels and the marker rail for the given width.
func (b *breadcrumb) view(t theme, width int) string {
	if b.totalWidth() > width {
		label := fmt.Sprintf("Step %d of %d  ·  ", b.active+1, len(b.labels))
		return t.subtleS.Render(label) + t.accentS.Render(b.labels[b.active]) + "\n" +
			lipgloss.NewStyle().Foreground(t.faint).Render(strings.Repeat("─", width))
	}
	var top strings.Builder
	for i, l := range b.labels {
		if i > 0 {
			top.WriteString(strings.Repeat(" ", crumbGap))
		}
		switch {
		case i < b.active:
			top.WriteString(t.mutedS.Render(l))
		case i == b.active:
			top.WriteString(lipgloss.NewStyle().Foreground(t.text).Bold(true).Render(l))
		default:
			top.WriteString(lipgloss.NewStyle().Foreground(t.faint).Render(l))
		}
	}

	start := int(math.Round(b.x.pos))
	end := int(math.Round(b.x.pos + b.w.pos))
	start = max(0, min(start, width))
	end = max(start, min(end, width))
	rail := lipgloss.NewStyle().Foreground(t.faint)
	var bottom strings.Builder
	bottom.WriteString(rail.Render(strings.Repeat("─", start)))
	marker := strings.Repeat("━", end-start)
	if t.rich() {
		bottom.WriteString(gradientText(marker, t.gradient[:3], false))
	} else {
		bottom.WriteString(t.accentS.Render(marker))
	}
	bottom.WriteString(rail.Render(strings.Repeat("─", width-end)))
	return top.String() + "\n" + bottom.String()
}
