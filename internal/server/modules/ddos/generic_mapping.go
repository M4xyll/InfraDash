package ddos

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// maxGenericItems bounds the items read from one response.
const maxGenericItems = 2000

// fieldPath is an optional item field mapping.
type fieldPath struct {
	path dotPath
	set  bool
}

func (f fieldPath) get(item any) (any, bool) {
	if !f.set {
		return nil, false
	}
	return f.path.lookup(item)
}

// genericMapping tells where the attack fields live in a provider response.
type genericMapping struct {
	items                          dotPath
	id, ip, status, started, ended fieldPath
	vector, bps, pps               fieldPath
	activeValue                    string
	bpsScale, ppsScale             int64 // unit multiplier towards raw rates
}

// genericConfig is the raw text configuration of the mapping (config keys
// of the ddos_generic_http type).
type genericConfig struct {
	ItemsPath, IDField, IPField, StatusField, ActiveValue     string
	StartedField, EndedField, VectorField, BpsField, PpsField string
	BpsUnit, PpsUnit                                          string
}

// compileMapping validates the configured paths.
func compileMapping(c genericConfig) (genericMapping, error) {
	var (
		m    genericMapping
		err  error
		errs []string
	)
	if m.items, err = parseDotPath(c.ItemsPath); err != nil {
		errs = append(errs, "items_path")
	}
	field := func(key, value string) fieldPath {
		value = strings.TrimSpace(value)
		if value == "" {
			return fieldPath{}
		}
		p, err := parseDotPath(value)
		if err != nil {
			errs = append(errs, key)
			return fieldPath{}
		}
		return fieldPath{path: p, set: true}
	}
	m.id = field("id_field", c.IDField)
	m.ip = field("ip_field", c.IPField)
	m.status = field("status_field", c.StatusField)
	m.started = field("started_field", c.StartedField)
	m.ended = field("ended_field", c.EndedField)
	m.vector = field("vector_field", c.VectorField)
	m.bps = field("bps_field", c.BpsField)
	m.pps = field("pps_field", c.PpsField)
	m.activeValue = strings.TrimSpace(c.ActiveValue)
	if scale, ok := rateScale(c.BpsUnit); ok {
		m.bpsScale = scale
	} else {
		errs = append(errs, "bps_unit")
	}
	if scale, ok := rateScale(c.PpsUnit); ok {
		m.ppsScale = scale
	} else {
		errs = append(errs, "pps_unit")
	}
	if len(errs) > 0 {
		return m, fmt.Errorf("invalid %s (fields use dot notation such as data.attacks; units are bps, kbps, mbps or gbps)", strings.Join(errs, ", "))
	}
	if !m.ip.set {
		return m, errors.New("ip_field is required")
	}
	if !m.id.set && !m.started.set {
		return m, errors.New("map id_field or started_field so that attacks can be told apart")
	}
	return m, nil
}

// extractResult is the outcome of reading one provider response.
type extractResult struct {
	Events    []Observation
	Skipped   int  // items without a usable IP or id
	Truncated bool // more than maxGenericItems items
}

// extract reads the attacks of a decoded JSON response (numbers decoded as
// json.Number).
func (m genericMapping) extract(doc any, now time.Time) (extractResult, error) {
	var res extractResult
	raw, ok := m.items.lookup(doc)
	if !ok {
		return res, errors.New("items_path was not found in the response")
	}
	arr, ok := raw.([]any)
	if !ok {
		return res, errors.New("items_path does not designate a JSON array")
	}
	if len(arr) > maxGenericItems {
		arr, res.Truncated = arr[:maxGenericItems], true
	}
	res.Events = make([]Observation, 0, len(arr))
	for _, item := range arr {
		o, ok := m.observation(item, now)
		if !ok {
			res.Skipped++
			continue
		}
		res.Events = append(res.Events, o)
	}
	return res, nil
}

// observation maps one item; ok=false when it has no valid IP or identity.
func (m genericMapping) observation(item any, now time.Time) (Observation, bool) {
	var o Observation
	ipRaw, _ := m.ip.get(item)
	addr, err := parseHostIP(scalarString(ipRaw))
	if err != nil {
		return o, false
	}
	o.IP = addr.String()

	// Unparseable timestamps are treated as unknown rather than dropping
	// the whole item.
	if v, found := m.started.get(item); found {
		if t, ok, err := parseTimestamp(v); err == nil && ok {
			o.StartedAt = t
		}
	}
	if v, found := m.ended.get(item); found {
		if t, ok, err := parseTimestamp(v); err == nil && ok {
			o.EndedAt = t
		}
	}
	if v, found := m.status.get(item); found {
		if m.activeValue != "" {
			o.Active = strings.EqualFold(scalarString(v), m.activeValue)
		} else {
			o.Active = truthy(v)
		}
	} else {
		o.Active = o.EndedAt.IsZero() || o.EndedAt.After(now)
	}

	if v, found := m.id.get(item); found {
		o.ExternalID = scalarString(v)
	}
	if o.ExternalID == "" {
		if o.StartedAt.IsZero() {
			return o, false
		}
		o.ExternalID = o.IP + "@" + strconv.FormatInt(o.StartedAt.Unix(), 10)
	}

	if v, found := m.vector.get(item); found {
		o.Vector = vectorString(v)
	}
	if v, found := m.bps.get(item); found {
		o.PeakBps, _ = scaledRate(v, m.bpsScale)
	}
	if v, found := m.pps.get(item); found {
		o.PeakPps, _ = scaledRate(v, m.ppsScale)
	}
	if obj, isObj := item.(map[string]any); isObj {
		o.Details = obj
	}
	return o, true
}

// vectorString renders a vector given as a scalar or a list of scalars
// (["UDP", "SYN"] -> "UDP, SYN").
func vectorString(v any) string {
	list, ok := v.([]any)
	if !ok {
		return scalarString(v)
	}
	parts := make([]string, 0, len(list))
	for _, x := range list {
		if s := scalarString(x); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}
