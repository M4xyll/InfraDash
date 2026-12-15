package ddos

import (
	"fmt"
	"net/netip"
	"sort"
	"time"
)

// ovhMitigation is one entry of /ip/{block}/mitigation.
type ovhMitigation struct {
	IP        string
	Auto      bool   // put on mitigation automatically (attack detected)
	Permanent bool   // deprecated by OVH, still honoured when set
	State     string // creationPending | ok | removalPending
}

// underAttack: OVH adds an address to auto-mitigation when it detects an
// attack and removes it once over; manual entries are permanent mitigation.
func (e ovhMitigation) underAttack() bool {
	return e.Auto && !e.Permanent && e.State != "removalPending"
}

func (e ovhMitigation) mode() string {
	if e.Permanent || !e.Auto {
		return MitigationPermanent
	}
	return MitigationAuto
}

// ovhBlock is what one sync read about an IP block.
type ovhBlock struct {
	Block   string
	Entries []ovhMitigation
}

// buildOVHBatch maps the blocks to observations. Each block is protected in
// 'auto' mode; addresses on mitigation are listed individually. An attack
// keeps the external id of the active event on the same address, else gets
// "ovh:<ip>:<first seen unix>".
func buildOVHBatch(blocks []ovhBlock, active map[string]activeEvent, now time.Time) ([]Observation, []ProtectedObservation) {
	var (
		obs       []Observation
		protected []ProtectedObservation
	)
	for _, b := range blocks {
		blockAttacked := false
		entries := make([]ProtectedObservation, 0, len(b.Entries))
		for _, e := range b.Entries {
			addr, err := parseHostIP(e.IP)
			if err != nil {
				continue
			}
			ip := addr.String()
			attacked := e.underAttack()
			entries = append(entries, ProtectedObservation{IP: ip, Mitigation: e.mode(), UnderAttack: attacked})
			if !attacked {
				continue
			}
			blockAttacked = true
			o := Observation{
				IP: ip, Active: true,
				Details: map[string]any{"block": b.Block, "mitigation_state": e.State},
			}
			if cur, ok := active[ip]; ok {
				o.ExternalID = cur.ExternalID
			} else {
				o.ExternalID = fmt.Sprintf("ovh:%s:%d", ip, now.Unix())
				o.StartedAt = now
			}
			obs = append(obs, o)
		}
		protected = append(protected, ProtectedObservation{IP: b.Block, Mitigation: MitigationAuto, UnderAttack: blockAttacked})
		protected = append(protected, entries...)
	}
	return obs, protected
}

// normalizeOVHBlocks validates configured blocks and returns them as CIDR
// strings (the API's ipBlock format, "203.0.113.7/32" for an address),
// sorted and de-duplicated. Messages do not name the field: callers do.
func normalizeOVHBlocks(in []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		p, err := parseAddrOrPrefix(s)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address or CIDR block", truncateForMessage(s))
		}
		c := p.String()
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if len(out) > maxOVHBlocks {
		return nil, fmt.Errorf("at most %d blocks can be monitored", maxOVHBlocks)
	}
	sort.Strings(out)
	return out, nil
}

// monitorableBlocks keeps the public blocks of a GET /ip listing (private
// vRack ranges are not exposed to attacks), sorted and de-duplicated.
func monitorableBlocks(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		p, err := parseAddrOrPrefix(s)
		if err != nil || p.Addr().IsPrivate() || p.Addr().IsLoopback() {
			continue
		}
		c := p.String()
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

// mitigationCapable reports blocks whose mitigation API can be queried
// (ipOnMitigation is IPv4-only).
func mitigationCapable(block string) bool {
	p, err := netip.ParsePrefix(block)
	return err == nil && p.Addr().Is4()
}

func truncateForMessage(s string) string {
	return cleanText(s, 64)
}
