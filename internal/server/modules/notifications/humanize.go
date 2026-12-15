package notifications

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// formatRate renders a per-second rate with SI prefixes: "1.2 Gbps", "150 kpps".
func formatRate(v float64, unit string) string {
	prefixes := []string{"", "k", "M", "G", "T", "P"}
	if unit == "bps" {
		prefixes[1] = "K" // conventional for bit rates
	}
	i := 0
	for math.Abs(v) >= 1000 && i < len(prefixes)-1 {
		v /= 1000
		i++
	}
	return formatNumber(v) + " " + prefixes[i] + unit
}

// formatNumber prints at most one decimal, dropping a trailing ".0".
func formatNumber(v float64) string {
	if math.Abs(v) >= 100 || v == math.Trunc(v) {
		return strconv.FormatFloat(math.Round(v), 'f', -1, 64)
	}
	s := strconv.FormatFloat(v, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0")
}

// formatPercent renders a usage percentage ("91%", "91.5%").
func formatPercent(v float64) string { return formatNumber(v) + "%" }

// formatDuration renders a coarse human duration: "45 s", "12 min",
// "2 h 5 min", "3 d 4 h".
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int64(d.Round(time.Second) / time.Second)
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 3600:
		return fmt.Sprintf("%d min", s/60)
	case s < 86400:
		h, m := s/3600, (s%3600)/60
		if m == 0 {
			return fmt.Sprintf("%d h", h)
		}
		return fmt.Sprintf("%d h %d min", h, m)
	default:
		days, h := s/86400, (s%86400)/3600
		if h == 0 {
			return fmt.Sprintf("%d d", days)
		}
		return fmt.Sprintf("%d d %d h", days, h)
	}
}

// kindLabel is the display label of an asset kind.
func kindLabel(kind string) string {
	switch kind {
	case "server":
		return "Server"
	case "vm":
		return "VM"
	case "container":
		return "Container"
	case "":
		return "Asset"
	}
	return kind
}

// orFallback returns s, or fallback when s is blank.
func orFallback(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// shortID returns the first 8 characters of an id (for unnamed subjects).
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
