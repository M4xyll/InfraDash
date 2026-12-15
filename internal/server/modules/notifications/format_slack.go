package notifications

import "strings"

// Slack Block Kit limits (https://api.slack.com/reference/block-kit/blocks).
const (
	slackHeaderMax    = 150
	slackSectionMax   = 3000
	slackFieldsMax    = 10
	slackFieldTextMax = 2000
)

type slackPayload struct {
	Text   string       `json:"text"` // notification/fallback text
	Blocks []slackBlock `json:"blocks"`
}

type slackBlock struct {
	Type     string      `json:"type"`
	Text     *slackText  `json:"text,omitempty"`
	Fields   []slackText `json:"fields,omitempty"`
	Elements []slackText `json:"elements,omitempty"`
}

type slackText struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Emoji bool   `json:"emoji,omitempty"`
}

// slackEscape escapes the three characters Slack's mrkdwn treats as control
// characters, which also neutralises <!channel>-style mentions.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func formatSlack(msg *Message, inst instanceInfo) ([]byte, error) {
	blocks := []slackBlock{{
		Type: "header",
		Text: &slackText{Type: "plain_text", Text: truncate(msg.HeadTitle(), slackHeaderMax), Emoji: true},
	}}
	if msg.Detail != "" {
		blocks = append(blocks, slackBlock{
			Type: "section",
			Text: &slackText{Type: "mrkdwn", Text: truncate(slackEscape(msg.Detail), slackSectionMax)},
		})
	}
	if len(msg.Fields) > 0 {
		fields := make([]slackText, 0, len(msg.Fields))
		for i, f := range msg.Fields {
			if i == slackFieldsMax {
				break
			}
			text := "*" + slackEscape(f.Name) + "*\n" + slackEscape(orFallback(f.Value, "-"))
			fields = append(fields, slackText{Type: "mrkdwn", Text: truncate(text, slackFieldTextMax)})
		}
		blocks = append(blocks, slackBlock{Type: "section", Fields: fields})
	}
	link := inst.linkFor(msg.Link)
	if link != "" {
		link = "<" + slackEscape(link) + "|Open in InfraDash>"
	}
	ctx := joinNonEmpty(" · ", slackEscape(inst.Name), msg.At.UTC().Format("2006-01-02 15:04:05 UTC"), link)
	blocks = append(blocks, slackBlock{Type: "context", Elements: []slackText{{Type: "mrkdwn", Text: ctx}}})
	return marshalJSON(slackPayload{Text: truncate(slackEscape(msg.Headline()), slackSectionMax), Blocks: blocks})
}
