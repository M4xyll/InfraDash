package integrations

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

// Limits on configuration values. They keep rows small and bound what a
// provider has to cope with; the request body limit (1 MiB) applies on top.
const (
	maxStringLen   = 1024
	maxURLLen      = 2048
	maxSecretLen   = 4096
	maxTextareaLen = 16384
	maxListItems   = 256
	maxListItemLen = 512
)

// isSecretField reports whether a field is stored encrypted. Password fields
// always are, whatever the provider declared.
func isSecretField(f integrationsapi.Field) bool {
	return f.Secret || f.Type == integrationsapi.FieldPassword
}

// secretCapable reports whether values of type t can be stored as secrets:
// secrets are kept as a string map, so only textual types qualify.
func secretCapable(t integrationsapi.FieldType) bool {
	switch t {
	case integrationsapi.FieldString, integrationsapi.FieldURL,
		integrationsapi.FieldPassword, integrationsapi.FieldTextarea:
		return true
	}
	return false
}

// normalizeValue checks a non-nil config value against its field and returns
// the canonical value to store, or a client-facing message. Empty values
// ("" or an empty list) are returned as nil: the caller treats them as absent.
func normalizeValue(f integrationsapi.Field, raw any) (any, string) {
	switch f.Type {
	case integrationsapi.FieldString:
		s, msg := textValue(raw, maxStringLen, false)
		return emptyToNil(s), msg
	case integrationsapi.FieldURL:
		s, msg := textValue(raw, maxURLLen, false)
		if msg == "" && s != "" && !httpx.IsHTTPURL(s) {
			msg = "must be an absolute http(s) URL"
		}
		return emptyToNil(s), msg
	case integrationsapi.FieldTextarea:
		s, msg := textValue(raw, maxTextareaLen, true)
		return emptyToNil(s), msg
	case integrationsapi.FieldSelect:
		s, msg := textValue(raw, maxStringLen, false)
		if msg != "" || s == "" {
			return emptyToNil(s), msg
		}
		for _, o := range f.Options {
			if o.Value == s {
				return s, ""
			}
		}
		return nil, "must be one of: " + optionValues(f.Options)
	case integrationsapi.FieldNumber:
		return numberValue(raw)
	case integrationsapi.FieldBoolean:
		return boolValue(raw)
	case integrationsapi.FieldStringList:
		return listValue(raw)
	case integrationsapi.FieldPassword:
		return nil, "is a secret field: send it in secrets"
	}
	return nil, "has an unsupported field type"
}

// normalizeSecret checks a non-empty secret value against its field. Passwords
// are kept verbatim (no trimming: surrounding spaces may be significant).
func normalizeSecret(f integrationsapi.Field, raw string) (string, string) {
	switch f.Type {
	case integrationsapi.FieldPassword:
		if utf8.RuneCountInString(raw) > maxSecretLen {
			return "", fmt.Sprintf("must be at most %d characters", maxSecretLen)
		}
		if hasControlChars(raw, false) {
			return "", "contains invalid characters"
		}
		return raw, ""
	case integrationsapi.FieldTextarea:
		return textValue(raw, maxTextareaLen, true)
	case integrationsapi.FieldURL:
		s, msg := textValue(raw, maxURLLen, false)
		if msg == "" && s != "" && !httpx.IsHTTPURL(s) {
			msg = "must be an absolute http(s) URL"
		}
		return s, msg
	default:
		return textValue(raw, maxSecretLen, false)
	}
}

// textValue validates a string value: trimmed, bounded, no control characters
// (newlines and tabs allowed when multiline).
func textValue(raw any, maxLen int, multiline bool) (string, string) {
	s, ok := raw.(string)
	if !ok {
		return "", "must be a string"
	}
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return "", "must be valid UTF-8"
	}
	if utf8.RuneCountInString(s) > maxLen {
		return "", fmt.Sprintf("must be at most %d characters", maxLen)
	}
	if hasControlChars(s, multiline) {
		return "", "contains invalid characters"
	}
	return s, ""
}

func hasControlChars(s string, multiline bool) bool {
	for _, r := range s {
		if r == 0x7f || (r < 0x20 && !(multiline && (r == '\n' || r == '\r' || r == '\t'))) {
			return true
		}
	}
	return false
}

// numberValue accepts JSON numbers and numeric strings (HTML forms send
// strings), plus Go numeric types for defaults written by providers; NaN and
// infinities are refused.
func numberValue(raw any) (any, string) {
	var n float64
	switch v := raw.(type) {
	case float64:
		n = v
	case float32:
		n = float64(v)
	case int:
		n = float64(v)
	case int32:
		n = float64(v)
	case int64:
		n = float64(v)
	case uint:
		n = float64(v)
	case uint32:
		n = float64(v)
	case uint64:
		n = float64(v)
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return nil, "must be a number"
		}
		n = f
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil, ""
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, "must be a number"
		}
		n = f
	default:
		return nil, "must be a number"
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return nil, "must be a finite number"
	}
	return n, ""
}

// boolValue accepts JSON booleans and the strings "true"/"false".
func boolValue(raw any) (any, string) {
	switch v := raw.(type) {
	case bool:
		return v, ""
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true":
			return true, ""
		case "false":
			return false, ""
		case "":
			return nil, ""
		}
	}
	return nil, "must be true or false"
}

// listValue accepts a JSON array of strings, or one string holding items
// separated by newlines or commas. Items are trimmed, empty ones dropped and
// duplicates removed (order kept).
func listValue(raw any) (any, string) {
	var items []string
	switch v := raw.(type) {
	case []any:
		for _, x := range v {
			s, ok := x.(string)
			if !ok {
				return nil, "must be a list of strings"
			}
			items = append(items, s)
		}
	case []string:
		items = v
	case string:
		items = strings.FieldsFunc(v, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' })
	default:
		return nil, "must be a list of strings"
	}
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		s, msg := textValue(it, maxListItemLen, false)
		if msg != "" {
			return nil, "items " + msg
		}
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if len(out) > maxListItems {
		return nil, fmt.Sprintf("must contain at most %d items", maxListItems)
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, ""
}

func emptyToNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func optionValues(opts []integrationsapi.Option) string {
	vals := make([]string, 0, len(opts))
	for _, o := range opts {
		vals = append(vals, o.Value)
	}
	return strings.Join(vals, ", ")
}
