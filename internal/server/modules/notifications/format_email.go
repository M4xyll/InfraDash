package notifications

import (
	"fmt"
	"strings"
)

// formatEmail renders msg as a plain-text RFC 5322 body (headers excluded:
// they are set by the SMTP delivery). One line per fact, a readable fallback
// rather than a marketing template — the recipients are operators.
func formatEmail(msg *Message, inst instanceInfo) string {
	var b strings.Builder
	b.WriteString(msg.HeadTitle())
	b.WriteString("\n\n")
	if d := strings.TrimSpace(msg.Detail); d != "" {
		b.WriteString(d)
		b.WriteString("\n\n")
	}
	for _, f := range msg.Fields {
		fmt.Fprintf(&b, "%s: %s\n", f.Name, f.Value)
	}
	if len(msg.Fields) > 0 {
		b.WriteString("\n")
	}
	if link := inst.linkFor(msg.Link); link != "" {
		fmt.Fprintf(&b, "View in InfraDash: %s\n", link)
	}
	fmt.Fprintf(&b, "\n-- \n%s\n", inst.Name)
	return b.String()
}
