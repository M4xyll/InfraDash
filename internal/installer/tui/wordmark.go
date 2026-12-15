package tui

import "strings"

// The InfraDash wordmark is drawn on an 8-pixel-high grid and rasterised
// with half blocks (▀ ▄ █), so each terminal row carries two pixel rows.
// Vertical stems are two cells wide and horizontal strokes one pixel high,
// which gives the letters a crisp, high-contrast look at only 4 rows.
var glyphs = map[rune][8]string{
	'I': {
		"####",
		".##.",
		".##.",
		".##.",
		".##.",
		".##.",
		".##.",
		"####",
	},
	'N': {
		"##....##",
		"###...##",
		"####..##",
		"##.##.##",
		"##..####",
		"##...###",
		"##....##",
		"##....##",
	},
	'F': {
		"#######",
		"##.....",
		"##.....",
		"######.",
		"##.....",
		"##.....",
		"##.....",
		"##.....",
	},
	'R': {
		"######.",
		"##...##",
		"##...##",
		"######.",
		"##.##..",
		"##..##.",
		"##...##",
		"##...##",
	},
	'A': {
		"..####..",
		".##..##.",
		"##....##",
		"##....##",
		"########",
		"##....##",
		"##....##",
		"##....##",
	},
	'D': {
		"######..",
		"##...##.",
		"##....##",
		"##....##",
		"##....##",
		"##....##",
		"##...##.",
		"######..",
	},
	'S': {
		".#######",
		"##......",
		"##......",
		".######.",
		"......##",
		"......##",
		"......##",
		"#######.",
	},
	'H': {
		"##....##",
		"##....##",
		"##....##",
		"########",
		"##....##",
		"##....##",
		"##....##",
		"##....##",
	},
}

// wordmarkText is the brand name rendered by the splash.
const wordmarkText = "INFRADASH"

// compactWordmark is used when the terminal is too narrow for the art.
const compactWordmark = "◆ I N F R A D A S H"

// rasterize renders text as half-block lines (letter spacing: 1 cell).
func rasterize(text string) []string {
	var rows [8]strings.Builder
	for i, r := range text {
		g, ok := glyphs[r]
		if !ok {
			continue
		}
		for y := range 8 {
			if i > 0 {
				rows[y].WriteByte('.')
			}
			rows[y].WriteString(g[y])
		}
	}
	lines := make([]string, 4)
	for line := range 4 {
		top, bottom := rows[2*line].String(), rows[2*line+1].String()
		var b strings.Builder
		for x := 0; x < len(top); x++ {
			b.WriteRune(halfBlock(top[x] == '#', bottom[x] == '#'))
		}
		lines[line] = b.String()
	}
	return lines
}

func halfBlock(top, bottom bool) rune {
	switch {
	case top && bottom:
		return '█'
	case top:
		return '▀'
	case bottom:
		return '▄'
	default:
		return ' '
	}
}

// wordmark is the rasterised brand name (computed once).
var wordmark = rasterize(wordmarkText)

// wordmarkWidth is the width in cells of the wordmark.
var wordmarkWidth = len([]rune(wordmark[0]))
