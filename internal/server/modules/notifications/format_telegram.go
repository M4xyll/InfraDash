package notifications

import (
	"html"
	"strings"
)

// telegramTextMax is the sendMessage text limit (characters after entity
// parsing; the raw HTML is kept under it to stay safe).
const telegramTextMax = 4096

type telegramPayload struct {
	ChatID             string              `json:"chat_id"`
	Text               string              `json:"text"`
	ParseMode          string              `json:"parse_mode"`
	LinkPreviewOptions telegramLinkPreview `json:"link_preview_options"`
}

type telegramLinkPreview struct {
	IsDisabled bool `json:"is_disabled"`
}

// formatTelegram renders a sendMessage call with parse_mode HTML. Every
// dynamic value is HTML-escaped: Telegram rejects the whole message on a
// stray "<", and names must not inject markup.
func formatTelegram(chatID string, msg *Message, inst instanceInfo) ([]byte, error) {
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(msg.HeadTitle()) + "</b>")
	if msg.Detail != "" {
		b.WriteString("\n" + html.EscapeString(msg.Detail))
	}
	if len(msg.Fields) > 0 {
		b.WriteString("\n")
		for _, f := range msg.Fields {
			b.WriteString("\n<b>" + html.EscapeString(f.Name) + ":</b> " + html.EscapeString(orFallback(f.Value, "-")))
		}
	}
	var footer []string
	if link := inst.linkFor(msg.Link); link != "" {
		footer = append(footer, `<a href="`+html.EscapeString(link)+`">Open in InfraDash</a>`)
	}
	if inst.Name != "" {
		footer = append(footer, "<i>"+html.EscapeString(inst.Name)+"</i>")
	}
	text := b.String()
	if len(footer) > 0 {
		text += "\n\n" + strings.Join(footer, " · ")
	}
	if len([]rune(text)) > telegramTextMax {
		// Truncating HTML could split a tag: fall back to the escaped headline.
		text = "<b>" + html.EscapeString(truncate(msg.Headline(), telegramTextMax-16)) + "</b>"
	}
	return marshalJSON(telegramPayload{
		ChatID:             chatID,
		Text:               text,
		ParseMode:          "HTML",
		LinkPreviewOptions: telegramLinkPreview{IsDisabled: true},
	})
}
