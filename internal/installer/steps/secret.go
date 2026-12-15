package steps

// Secret holds a sensitive value (enrollment token, Proxmox token secret).
// Its String/GoString/MarshalText methods never reveal the value, so a
// Secret accidentally passed to fmt, slog or encoding/json cannot leak.
type Secret string

const redactedMarker = "[redacted]"

// Reveal returns the raw value. Call it only where the value is handed to
// its single legitimate consumer (a child process environment variable).
func (s Secret) Reveal() string { return string(s) }

// IsZero reports whether the secret is empty.
func (s Secret) IsZero() bool { return s == "" }

// String implements fmt.Stringer without revealing the value.
func (s Secret) String() string {
	if s == "" {
		return ""
	}
	return redactedMarker
}

// GoString implements fmt.GoStringer without revealing the value.
func (s Secret) GoString() string { return s.String() }

// MarshalText implements encoding.TextMarshaler without revealing the value.
func (s Secret) MarshalText() ([]byte, error) { return []byte(s.String()), nil }
