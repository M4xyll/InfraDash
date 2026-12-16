package notifications

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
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
		if typ == TypeEmail {
			s, ok := normalizeEmailConfig(v, k, val)
			if !ok {
				continue // normalizeEmailConfig already reported the error
			}
			out[k] = s
		}
	}
	for _, k := range spec.config {
		if _, ok := out[k.name]; !ok && k.required {
			v.Add("config."+k.name, "is required")
		}
	}
	return out
}

// normalizeEmailConfig validates one email channel setting and returns the
// value to store. ok is false when the error has already been reported.
func normalizeEmailConfig(v *httpx.Validator, key string, val any) (string, bool) {
	s, ok := val.(string)
	if !ok {
		// A JSON number is meaningful only for the port.
		if f, isNum := val.(float64); isNum && key == keySMTPPort && f == math.Trunc(f) && f > 0 && f <= 65535 {
			return strconv.FormatInt(int64(f), 10), true
		}
		v.Add("config."+key, "must be a string")
		return "", false
	}
	s = strings.TrimSpace(s)
	switch key {
	case keySMTPHost:
		if msg := checkSMTPHost(s); msg != "" {
			v.Add("config."+key, msg)
			return "", false
		}
	case keySMTPPort:
		if s == "" {
			return "", true // default applied at delivery
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 65535 {
			v.Add("config."+key, "must be a port between 1 and 65535")
			return "", false
		}
	case keySMTPUsername:
		if utf8.RuneCountInString(s) > maxEmailAddrLength || strings.ContainsAny(s, " \t\r\n\x00") {
			v.Add("config."+key, "must be a username without spaces or control characters")
			return "", false
		}
	case keyEmailFrom, keyEmailTo:
		addrs := splitEmailList(s)
		if key == keyEmailFrom && len(addrs) > 1 {
			v.Add("config."+key, "must be a single email address")
			return "", false
		}
		if len(addrs) == 0 {
			v.Add("config."+key, "must contain at least one email address")
			return "", false
		}
		for _, a := range addrs {
			if !isEmailAddress(a) {
				v.Add("config."+key, "must be valid email addresses separated by commas")
				return "", false
			}
		}
		return strings.Join(addrs, ", "), true
	}
	return s, true
}

// splitEmailList splits a comma (or semicolon) separated address list,
// trimming and dropping empties.
func splitEmailList(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' })
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

const maxEmailAddrLength = 254

var emailAddrRe = regexp.MustCompile(`^[^\s@,;<>"]{1,64}@[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$`)

// isEmailAddress reports whether s looks like a deliverable address (local@
// domain.tld, ASCII, no spaces). It is intentionally stricter than RFC 5322:
// the address is put in a SMTP envelope and a header, where exotic forms
// cause more harm than value.
func isEmailAddress(s string) bool {
	return len(s) <= maxEmailAddrLength && emailAddrRe.MatchString(s)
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
	case key == keySMTPPassword:
		if utf8.RuneCountInString(val) > 512 {
			return "must be at most 512 characters"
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
