package realtime

import "strings"

// originPatterns converts trusted origins into websocket.AcceptOptions
// OriginPatterns. The library matches them with path.Match against
// "scheme://host" (patterns containing "://"), so glob metacharacters (the
// brackets of IPv6 literals notably) are escaped to match literally. The
// request's own host is always accepted by the library.
func originPatterns(origins []string) []string {
	out := make([]string, 0, len(origins))
	for _, o := range origins {
		out = append(out, escapeGlob(o))
	}
	return out
}

func escapeGlob(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '*', '?', '[', ']':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
