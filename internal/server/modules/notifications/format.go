package notifications

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"unicode/utf8"
)

// defaultTelegramAPI is the Bot API base URL (overridable in tests).
const defaultTelegramAPI = "https://api.telegram.org"

// outbound is a fully rendered HTTP request. URL may embed credentials
// (webhook tokens, bot token): it must never be logged or returned.
type outbound struct {
	URL    string
	Header http.Header
	Body   []byte
	Host   string // safe to show in errors
}

// errMissingSecret is returned when a channel lacks the secret it needs
// (e.g. secrets could not be decrypted after a key change).
var errMissingSecret = errors.New("the channel is missing its credentials: edit it and enter them again")

// buildRequest renders msg for ch.
func buildRequest(ch *runtimeChannel, msg *Message, inst instanceInfo, telegramAPI string) (outbound, error) {
	var (
		target string
		body   []byte
		header = http.Header{}
		err    error
	)
	switch ch.Type {
	case TypeWebhook:
		target = ch.Secrets[keyURL]
		body, err = formatWebhook(msg, inst)
		if err == nil {
			header.Set("X-InfraDash-Event", msg.Event)
			if secret := ch.Secrets[keySigningSecret]; secret != "" {
				header.Set("X-InfraDash-Signature", signBody(secret, body))
			}
		}
	case TypeDiscord:
		target = ch.Secrets[keyWebhookURL]
		body, err = formatDiscord(msg, inst)
	case TypeSlack:
		target = ch.Secrets[keyWebhookURL]
		body, err = formatSlack(msg, inst)
	case TypeTelegram:
		token := ch.Secrets[keyBotToken]
		if token == "" {
			return outbound{}, errMissingSecret
		}
		target = telegramAPI + "/bot" + token + "/sendMessage"
		body, err = formatTelegram(ch.configString(keyChatID), msg, inst)
	default:
		return outbound{}, errors.New("unsupported channel type")
	}
	if err != nil {
		return outbound{}, err
	}
	if target == "" {
		return outbound{}, errMissingSecret
	}
	u, perr := url.Parse(target)
	if perr != nil || u.Host == "" {
		return outbound{}, errors.New("the channel URL is invalid")
	}
	header.Set("Content-Type", "application/json")
	return outbound{URL: target, Header: header, Body: body, Host: u.Hostname()}, nil
}

// marshalJSON encodes without HTML escaping (payloads are not embedded in
// HTML, and chat formats carry markup characters such as "<b>").
func marshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// truncate shortens s to at most max runes, marking the cut with "…".
func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}
