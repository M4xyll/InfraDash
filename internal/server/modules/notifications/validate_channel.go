package notifications

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/infradash/infradash/internal/server/httpx"
)

const (
	maxNameLength       = 100
	minSigningSecretLen = 16
	maxSigningSecretLen = 512
)

var (
	botTokenRe     = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{30,100}$`)
	chatNumericRe  = regexp.MustCompile(`^-?[0-9]{1,20}$`)
	chatUsernameRe = regexp.MustCompile(`^@[A-Za-z][A-Za-z0-9_]{3,31}$`)
)

// validateName returns the trimmed channel name.
func validateName(v *httpx.Validator, name string) string {
	name = strings.TrimSpace(name)
	v.Required("name", name)
	v.MaxLen("name", name, maxNameLength)
	v.NoControlChars("name", name, false)
	return name
}

// normalizeEvents validates a subscription list and returns it de-duplicated
// in canonical order (never nil).
func normalizeEvents(v *httpx.Validator, in []string) []string {
	want := make(map[string]bool, len(in))
	for _, e := range in {
		if !isNotificationEvent(e) {
			v.Add("events", "must only contain: "+strings.Join(notificationEvents, ", "))
			return []string{}
		}
		want[e] = true
	}
	out := make([]string, 0, len(want))
	for _, e := range notificationEvents {
		if want[e] {
			out = append(out, e)
		}
	}
	return out
}

func isNotificationEvent(e string) bool {
	for _, x := range notificationEvents {
		if x == e {
			return true
		}
	}
	return false
}

// normalizeConfig validates the non-secret settings of a channel and returns
// the value to store (never nil). Unknown keys are refused.
func normalizeConfig(v *httpx.Validator, typ string, in map[string]any) map[string]any {
	spec := typeSpecs[typ]
	out := map[string]any{}
	for k, val := range in {
		if !spec.hasConfig(k) {
			v.Add("config."+k, "is not a setting of "+typ+" channels")
			continue
		}
		if k == keyChatID {
			id, ok := normalizeChatID(val)
			if !ok {
				v.Add("config.chat_id", "must be a numeric chat id or an @channel username")
				continue
			}
			out[k] = id
		}
	}
	for _, k := range spec.config {
		if _, ok := out[k.name]; !ok && k.required {
			v.Add("config."+k.name, "is required")
		}
	}
	return out
}

// normalizeChatID accepts a Telegram chat id given as a JSON number or string
// and returns its string form (the Bot API accepts both).
func normalizeChatID(val any) (string, bool) {
	switch x := val.(type) {
	case string:
		s := strings.TrimSpace(x)
		if chatNumericRe.MatchString(s) || chatUsernameRe.MatchString(s) {
			return s, true
		}
	case float64:
		// JSON numbers decode as float64: only exact integers are meaningful.
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return strconv.FormatInt(int64(x), 10), true
		}
	}
	return "", false
}

// validateSecretUpdates checks the keys and the formats of provided secret
// values ("" clears a value and is always accepted here; requiredness is
// checked on the merged result by checkRequiredSecrets).
func validateSecretUpdates(v *httpx.Validator, typ string, provided map[string]string) {
	spec := typeSpecs[typ]
	for k, raw := range provided {
		field := "secrets." + k
		if !spec.hasSecret(k) {
			v.Add(field, "is not a secret of "+typ+" channels")
			continue
		}
		val := strings.TrimSpace(raw)
		if val == "" {
			continue
		}
		if msg := checkSecretValue(typ, k, val); msg != "" {
			v.Add(field, msg)
		}
	}
}

// checkSecretValue returns a client-facing message ("" when valid). Messages
// never echo the value.
func checkSecretValue(typ, key, val string) string {
	switch {
	case key == keyURL:
		return checkWebhookURL(val)
	case key == keyWebhookURL && typ == TypeDiscord:
		return checkDiscordURL(val)
	case key == keyWebhookURL && typ == TypeSlack:
		return checkSlackURL(val)
	case key == keyBotToken:
		if !botTokenRe.MatchString(val) {
			return "must be a Telegram bot token (123456789:ABC...)"
		}
	case key == keySigningSecret:
		n := utf8.RuneCountInString(val)
		if n < minSigningSecretLen || n > maxSigningSecretLen {
			return "must be between 16 and 512 characters"
		}
		for _, r := range val {
			if r < 0x20 || r == 0x7f {
				return "contains invalid characters"
			}
		}
	}
	return ""
}

// checkRequiredSecrets ensures every required secret has a value after merge.
func checkRequiredSecrets(v *httpx.Validator, typ string, merged map[string]string) {
	for _, k := range typeSpecs[typ].secrets {
		if k.required && merged[k.name] == "" {
			v.Add("secrets."+k.name, "is required")
		}
	}
}
