package steps

import (
	"regexp"
	"strings"
	"sync"
)

// tokenPattern matches InfraDash tokens (enrollment, agent, API) anywhere in
// a line, so even secrets the engine does not know about (e.g. printed by a
// future agent version) never reach a log.
var tokenPattern = regexp.MustCompile(`\bid[aet]_[A-Za-z0-9]{8,}`)

// secretKeyPattern masks "key: value" / "key=value" pairs whose key looks
// sensitive (token_secret, agent_token, password, ...).
var secretKeyPattern = regexp.MustCompile(`(?i)("?(?:[a-z_]*token[a-z_]*|[a-z_]*secret[a-z_]*|password|value)"?\s*[:=]\s*"?)([^\s",}]{6,})`)

// Redactor removes secrets from text before it is logged or displayed.
type Redactor struct {
	mu      sync.RWMutex
	secrets []string
}

// NewRedactor returns a redactor that knows the given secrets.
func NewRedactor(secrets ...string) *Redactor {
	r := &Redactor{}
	for _, s := range secrets {
		r.Add(s)
	}
	return r
}

// Add registers a secret value. Short values are ignored to avoid masking
// unrelated text.
func (r *Redactor) Add(secret string) {
	secret = strings.TrimSpace(secret)
	if len(secret) < 6 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.secrets {
		if s == secret {
			return
		}
	}
	r.secrets = append(r.secrets, secret)
}

// Redact returns s with every known secret and token-looking value masked.
func (r *Redactor) Redact(s string) string {
	if r == nil {
		return s
	}
	r.mu.RLock()
	for _, secret := range r.secrets {
		s = strings.ReplaceAll(s, secret, redactedMarker)
	}
	r.mu.RUnlock()
	s = tokenPattern.ReplaceAllStringFunc(s, func(m string) string { return m[:4] + redactedMarker })
	return secretKeyPattern.ReplaceAllString(s, "${1}"+redactedMarker)
}

// RedactError returns an error whose message is redacted but which still
// unwraps to err (so hints survive).
func (r *Redactor) RedactError(err error) error {
	if err == nil {
		return nil
	}
	return &redactedError{msg: r.Redact(err.Error()), err: err}
}
