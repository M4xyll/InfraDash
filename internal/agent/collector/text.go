package collector

import (
	"strings"
	"unicode"
)

// sanitizeText strips control characters, collapses whitespace and bounds
// the length of text coming from local daemons or commands before it is
// logged or sent to the server.
func sanitizeText(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut]
}
