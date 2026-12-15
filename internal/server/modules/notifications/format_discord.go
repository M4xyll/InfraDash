package notifications

import (
	"strings"
	"time"
)

// Discord embed limits (https://discord.com/developers/docs/resources/message#embed-object-embed-limits).
const (
	discordTitleMax       = 256
	discordDescriptionMax = 4096
	discordFieldsMax      = 25
	discordFieldNameMax   = 256
	discordFieldValueMax  = 1024
	discordFooterMax      = 2048
)

// severityColor is the embed colour per severity.
var severityColor = map[severity]int{
	sevInfo:     0x3E63DD, // blue
	sevOK:       0x30A46C, // green
	sevWarning:  0xF5A524, // orange
	sevCritical: 0xE5484D, // red
}

type discordPayload struct {
	Embeds          []discordEmbed  `json:"embeds"`
	AllowedMentions discordMentions `json:"allowed_mentions"`
}

type discordEmbed struct {
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	URL         string         `json:"url,omitempty"`
	Color       int            `json:"color"`
	Fields      []discordField `json:"fields,omitempty"`
	Timestamp   string         `json:"timestamp"`
	Footer      *discordFooter `json:"footer,omitempty"`
}

type discordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordFooter struct {
	Text string `json:"text"`
}

// discordMentions disables every mention: asset names are user-controlled
// and must never ping @everyone.
type discordMentions struct {
	Parse []string `json:"parse"`
}

// discordEscaper backslash-escapes Discord markdown: values such as backup
// messages or DDoS vectors come from external systems and must not render
// as masked links ("[click](https://...)") or formatting.
var discordEscaper = strings.NewReplacer(
	`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`,
	"[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`, "<", `\<`, ">", `\>`, "#", `\#`,
)

func discordEscape(s string) string { return discordEscaper.Replace(s) }

func formatDiscord(msg *Message, inst instanceInfo) ([]byte, error) {
	e := discordEmbed{
		Title:       truncate(discordEscape(msg.HeadTitle()), discordTitleMax),
		Description: truncate(discordEscape(msg.Detail), discordDescriptionMax),
		URL:         inst.linkFor(msg.Link),
		Color:       severityColor[msg.Severity],
		Timestamp:   msg.At.UTC().Format(time.RFC3339),
	}
	for i, f := range msg.Fields {
		if i == discordFieldsMax {
			break
		}
		e.Fields = append(e.Fields, discordField{
			Name:   truncate(discordEscape(orFallback(f.Name, "-")), discordFieldNameMax),
			Value:  truncate(discordEscape(orFallback(f.Value, "-")), discordFieldValueMax),
			Inline: true,
		})
	}
	if inst.Name != "" {
		e.Footer = &discordFooter{Text: truncate(inst.Name, discordFooterMax)} // footers render no markdown
	}
	return marshalJSON(discordPayload{Embeds: []discordEmbed{e}, AllowedMentions: discordMentions{Parse: []string{}}})
}
