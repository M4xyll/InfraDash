package ddos

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Observation is one attack as reported by a provider (polling or webhook).
// It is the common currency of every provider: the store turns observations
// into ddos_events rows.
type Observation struct {
	ExternalID string // stable per integration; one attack = one id
	IP         string // attacked address (no prefix length)
	Active     bool
	Vector     string
	PeakBps    *int64
	PeakPps    *int64
	StartedAt  time.Time // zero = unknown (first seen now)
	EndedAt    time.Time // zero = unknown (now, when !Active)
	Details    map[string]any
}

// ProtectedObservation is an address or block covered by a provider.
type ProtectedObservation struct {
	IP          string // address or CIDR block
	Mitigation  string // auto | permanent | off | unknown
	UnderAttack bool
}

// Batch is what a provider hands to the store in one go.
type Batch struct {
	Events []Observation
	// EndMissing ends the integration's active events absent from Events:
	// polling providers report every ongoing attack on each sync, so an
	// attack they no longer list is over. Webhooks never set it.
	EndMissing bool
	Protected  []ProtectedObservation
	// ReplaceProtected deletes the integration's protected IPs absent from
	// Protected (the provider returned its complete list).
	ReplaceProtected bool
	// EndedIsFinal keeps ended attacks ended when reported active again. Push
	// deliveries can arrive out of order (sender retries): a late "active"
	// must not reopen an attack that nothing would ever end again. Polling
	// providers leave it false: their next poll corrects any flapping.
	EndedIsFinal bool
}

// Limits applied to provider data before it reaches the database.
const (
	maxExternalIDLen = 200
	maxVectorLen     = 128
	maxDetailsBytes  = 16 << 10
	// futureSkew tolerates provider clocks slightly ahead of ours.
	futureSkew = 5 * time.Minute
)

// normalizeObservation validates and cleans o. now is used to clamp
// timestamps from the future.
func normalizeObservation(o Observation, now time.Time) (Observation, error) {
	o.ExternalID = strings.TrimSpace(o.ExternalID)
	if o.ExternalID == "" {
		return o, fmt.Errorf("missing id")
	}
	if hasControl(o.ExternalID) {
		return o, fmt.Errorf("id contains invalid characters")
	}
	if len(o.ExternalID) > maxExternalIDLen {
		// Long ids are hashed rather than truncated: truncation could merge
		// distinct attacks sharing a prefix.
		sum := sha256.Sum256([]byte(o.ExternalID))
		o.ExternalID = "sha256:" + hex.EncodeToString(sum[:])
	}
	addr, err := parseHostIP(o.IP)
	if err != nil {
		return o, err
	}
	o.IP = addr.String()
	o.Vector = cleanText(o.Vector, maxVectorLen)
	if o.PeakBps != nil && *o.PeakBps < 0 {
		o.PeakBps = nil
	}
	if o.PeakPps != nil && *o.PeakPps < 0 {
		o.PeakPps = nil
	}
	limit := now.Add(futureSkew)
	if !o.StartedAt.IsZero() {
		o.StartedAt = o.StartedAt.UTC()
		if o.StartedAt.After(limit) {
			o.StartedAt = now
		}
	}
	if o.Active {
		o.EndedAt = time.Time{}
	} else if !o.EndedAt.IsZero() {
		o.EndedAt = o.EndedAt.UTC()
		if o.EndedAt.After(limit) {
			o.EndedAt = now
		}
		if !o.StartedAt.IsZero() && o.EndedAt.Before(o.StartedAt) {
			o.EndedAt = o.StartedAt
		}
	}
	o.Details = boundDetails(o.Details)
	return o, nil
}

// normalizeProtected validates p; blocks are stored in canonical form and a
// single-address block is stored as the address.
func normalizeProtected(p ProtectedObservation) (ProtectedObservation, error) {
	prefix, err := parseAddrOrPrefix(p.IP)
	if err != nil {
		return p, err
	}
	p.IP = formatPrefix(prefix)
	switch p.Mitigation {
	case MitigationAuto, MitigationPermanent, MitigationOff, MitigationUnknown:
	default:
		p.Mitigation = MitigationUnknown
	}
	return p, nil
}

// parseHostIP parses a single address (IPv4-mapped IPv6 is unmapped; zones
// are rejected).
func parseHostIP(s string) (netip.Addr, error) {
	s = strings.TrimSpace(s)
	if addr, err := netip.ParseAddr(s); err == nil && addr.Zone() == "" {
		return addr.Unmap(), nil
	}
	// A single-host prefix (203.0.113.7/32, 2001:db8::1/128) denotes exactly
	// one address; wider prefixes are rejected: they are not a host and some
	// providers (HolyCloud) still report attacked hosts as /32.
	if p, err := netip.ParsePrefix(s); err == nil && p.Bits() == p.Addr().BitLen() {
		return p.Addr().Unmap(), nil
	}
	return netip.Addr{}, fmt.Errorf("invalid IP address")
}

// parseAddrOrPrefix accepts "203.0.113.7" or "203.0.113.0/24" and returns the
// masked prefix.
func parseAddrOrPrefix(s string) (netip.Prefix, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil || p.Addr().Zone() != "" {
			return netip.Prefix{}, fmt.Errorf("invalid IP block")
		}
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		return p.Masked(), nil
	}
	addr, err := parseHostIP(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

// formatPrefix prints single-address prefixes without their length.
func formatPrefix(p netip.Prefix) string {
	if p.IsSingleIP() {
		return p.Addr().String()
	}
	return p.String()
}

// cleanText trims, removes control characters and caps the length (runes).
func cleanText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		s = strings.TrimSpace(string([]rune(s)[:max]))
	}
	return s
}

func hasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0 || !utf8.ValidString(s)
}

// boundDetails keeps details JSON-encodable and reasonably small: provider
// payloads are stored verbatim and must not bloat the table.
func boundDetails(d map[string]any) map[string]any {
	if len(d) == 0 {
		return map[string]any{}
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return map[string]any{"invalid": true}
	}
	if len(raw) > maxDetailsBytes {
		return map[string]any{"truncated": true}
	}
	return d
}
