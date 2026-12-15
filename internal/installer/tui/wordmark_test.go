package tui

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWordmarkRaster(t *testing.T) {
	if len(wordmark) != 4 {
		t.Fatalf("wordmark has %d lines, want 4", len(wordmark))
	}
	for i, l := range wordmark {
		if w := utf8.RuneCountInString(l); w != wordmarkWidth {
			t.Errorf("line %d width %d, want %d", i, w, wordmarkWidth)
		}
	}
	if wordmarkWidth > 76 {
		t.Errorf("wordmark too wide for an 80-column terminal: %d", wordmarkWidth)
	}
	for r, g := range glyphs {
		for y, row := range g {
			if len(row) != len(g[0]) {
				t.Errorf("glyph %q row %d has inconsistent width", r, y)
			}
		}
	}
	t.Logf("\n%s", strings.Join(wordmark, "\n"))
}

func TestHalfBlock(t *testing.T) {
	if halfBlock(true, true) != '█' || halfBlock(true, false) != '▀' || halfBlock(false, true) != '▄' || halfBlock(false, false) != ' ' {
		t.Error("halfBlock mapping wrong")
	}
}
