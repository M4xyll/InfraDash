package cli

import (
	"fmt"
	"strings"
	"time"
)

// humanBytes renders a byte count with binary units ("12.3 GiB").
func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit && exp < 5; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// humanBps renders a bit rate with decimal units ("12.5 Mb/s").
func humanBps(bps uint64) string {
	const unit = 1000
	if bps < unit {
		return fmt.Sprintf("%d b/s", bps)
	}
	div, exp := uint64(unit), 0
	for m := bps / unit; m >= unit && exp < 5; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cb/s", float64(bps)/float64(div), "kMGTPE"[exp])
}

// humanDuration renders an uptime-like duration ("3d 4h 12m", "42s").
func humanDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	days := int(d / (24 * time.Hour))
	hours := int(d % (24 * time.Hour) / time.Hour)
	mins := int(d % time.Hour / time.Minute)
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 || days > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	parts = append(parts, fmt.Sprintf("%dm", mins))
	return strings.Join(parts, " ")
}

// percent renders used/total as a percentage ("" when total is 0).
func percent(used, total uint64) string {
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("%.0f%%", float64(used)/float64(total)*100)
}

// ago renders the age of t relative to now ("12s ago").
func ago(now, t time.Time) string {
	d := now.Sub(t)
	if d < 0 {
		return "in the future (clock skew?)"
	}
	return humanDuration(d.Round(time.Second)) + " ago"
}
