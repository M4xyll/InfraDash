// Package format holds the human-readable formatting shared by the TUI and
// the plain renderer, so both display sizes, speeds and durations alike.
package format

import (
	"fmt"
	"strings"
	"time"
)

// Bytes renders a size with decimal units (MB = 10^6, like download tools).
func Bytes(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "kMGTP"[exp])
}

// Rate renders a throughput in bytes per second.
func Rate(bytesPerSec float64) string {
	if bytesPerSec <= 0 {
		return "–"
	}
	return Bytes(int64(bytesPerSec)) + "/s"
}

// Duration renders short durations compactly: 850ms, 2.4s, 1m05s.
func Duration(d time.Duration) string {
	switch {
	case d <= 0:
		return "0s"
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < 10*time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Round(time.Second).Seconds()))
	default:
		d = d.Round(time.Second)
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
}

// ETA renders a remaining time ("" when unknown).
func ETA(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d < time.Second {
		return "<1s"
	}
	return Duration(d.Round(time.Second))
}

// Percent renders a fraction as an integer percentage.
func Percent(f float64) string {
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return fmt.Sprintf("%d%%", int(f*100+0.5))
}

// Version prefixes a numeric version with "v" (once); other labels such as
// "dev" are returned unchanged.
func Version(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "unknown"
	}
	if t := strings.TrimPrefix(v, "v"); t != "" && t[0] >= '0' && t[0] <= '9' {
		return "v" + t
	}
	return v // "dev", commit hashes…
}

// Mask hides a secret, keeping its prefix and last characters for recognition.
func Mask(s string) string {
	if len(s) <= 10 {
		return strings.Repeat("•", len(s))
	}
	return s[:4] + strings.Repeat("•", 8) + s[len(s)-4:]
}
