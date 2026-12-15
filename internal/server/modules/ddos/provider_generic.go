package ddos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
)

// Default field mappings of the generic HTTP provider.
var genericDefaults = map[string]string{
	"items_path":    "",
	"id_field":      "id",
	"ip_field":      "ip",
	"status_field":  "status",
	"active_value":  "active",
	"started_field": "started_at",
	"ended_field":   "ended_at",
	"vector_field":  "vector",
	"bps_field":     "peak_bps",
	"pps_field":     "peak_pps",
	"bps_unit":      "bps",
	"pps_unit":      "bps",
}

func (m *Module) genericTypeDef() integrationsapi.TypeDef {
	str := func(key, label, help string) integrationsapi.Field {
		f := integrationsapi.Field{Key: key, Label: label, Type: integrationsapi.FieldString, Help: help}
		if d := genericDefaults[key]; d != "" {
			f.Default = d
		}
		return f
	}
	fields := []integrationsapi.Field{
		{Key: "url", Label: "API URL", Type: integrationsapi.FieldURL, Required: true,
			Placeholder: "https://mitigation.example.net/api/attacks",
			Help:        "Endpoint returning the attacks as JSON. Put API keys in the headers, not in the URL."},
		{Key: "method", Label: "HTTP method", Type: integrationsapi.FieldSelect, Required: true, Default: "GET",
			Options: []integrationsapi.Option{{Value: "GET", Label: "GET"}, {Value: "POST", Label: "POST"}}},
		{Key: "headers", Label: "Request headers", Type: integrationsapi.FieldTextarea, Secret: true,
			Placeholder: "Authorization: Bearer …",
			Help:        "One \"Name: value\" per line. Stored encrypted."},
		str("items_path", "Items path", "Dot path to the array of attacks (e.g. data.attacks); empty when the response is the array."),
		str("id_field", "ID field", "Unique attack identifier. When empty, IP + start time identify an attack."),
		str("ip_field", "IP field", "Attacked IP address."),
		str("status_field", "Status field", "When empty, an attack is active until it has an end time."),
		str("active_value", "Active value", "Status value meaning the attack is ongoing (case-insensitive); empty = any truthy value."),
		str("started_field", "Start time field", "RFC 3339 or unix timestamp (s/ms)."),
		str("ended_field", "End time field", "RFC 3339 or unix timestamp (s/ms)."),
		str("vector_field", "Vector field", "Attack vector, e.g. \"UDP flood\"."),
		str("bps_field", "Peak bps field", "Peak traffic in bits per second."),
		{Key: "bps_unit", Label: "Peak bps unit", Type: integrationsapi.FieldSelect, Default: "bps",
			Options: []integrationsapi.Option{{Value: "bps", Label: "bps"}, {Value: "kbps", Label: "kbps"},
				{Value: "mbps", Label: "Mbps"}, {Value: "gbps", Label: "Gbps"}},
			Help: "Unit the value of the peak bps field is expressed in; stored as bits per second."},
		str("pps_field", "Peak pps field", "Peak packets per second."),
		{Key: "pps_unit", Label: "Peak pps unit", Type: integrationsapi.FieldSelect, Default: "bps",
			Options: []integrationsapi.Option{{Value: "bps", Label: "pps"}, {Value: "kbps", Label: "kpps"},
				{Value: "mbps", Label: "Mpps"}, {Value: "gbps", Label: "Gpps"}},
			Help: "Unit the value of the peak pps field is expressed in; stored as packets per second."},
	}
	return integrationsapi.TypeDef{
		Type:            TypeGenericHTTP,
		Category:        integrationsapi.CategoryDDoS,
		Name:            "Generic HTTP (JSON) anti-DDoS API",
		Description:     "Poll any HTTP endpoint returning attacks as JSON and map its fields.",
		Fields:          fields,
		SupportsSync:    true,
		SupportsWebhook: false,
		New: func(inst *integrationsapi.Instance) (integrationsapi.Runner, error) {
			return m.newGenericRunner(inst)
		},
		Validate: validateGenericConfig,
	}
}

// genericRunner polls one generic HTTP integration.
type genericRunner struct {
	m       *Module
	id      string
	url     string
	method  string
	headers http.Header
	mapping genericMapping
	client  *http.Client
}

func (m *Module) newGenericRunner(inst *integrationsapi.Instance) (*genericRunner, error) {
	rawURL := strings.TrimSpace(inst.String("url"))
	if err := validateProviderURL(rawURL); err != nil {
		return nil, err
	}
	method := strings.ToUpper(strings.TrimSpace(inst.String("method")))
	if method == "" {
		method = http.MethodGet
	}
	if method != http.MethodGet && method != http.MethodPost {
		return nil, fmt.Errorf("method must be GET or POST")
	}
	headers, err := parseHeaderLines(inst.Secret("headers"))
	if err != nil {
		return nil, err
	}
	mapping, err := compileMapping(genericConfigOf(inst))
	if err != nil {
		return nil, err
	}
	return &genericRunner{
		m: m, id: inst.ID, url: rawURL, method: method, headers: headers,
		mapping: mapping, client: m.genericHTTP,
	}, nil
}

// genericConfigOf reads the mapping of an instance: absent keys take their
// default, a blank ip_field too (the IP is the one mandatory mapping).
func genericConfigOf(inst *integrationsapi.Instance) genericConfig {
	cfg := func(key string) string {
		if _, present := inst.Config[key]; present {
			return inst.String(key)
		}
		return genericDefaults[key]
	}
	ipField := cfg("ip_field")
	if strings.TrimSpace(ipField) == "" {
		ipField = genericDefaults["ip_field"]
	}
	return genericConfig{
		ItemsPath: cfg("items_path"), IDField: cfg("id_field"), IPField: ipField,
		StatusField: cfg("status_field"), ActiveValue: cfg("active_value"),
		StartedField: cfg("started_field"), EndedField: cfg("ended_field"),
		VectorField: cfg("vector_field"), BpsField: cfg("bps_field"), PpsField: cfg("pps_field"),
		BpsUnit: cfg("bps_unit"), PpsUnit: cfg("pps_unit"),
	}
}

// validateProviderURL accepts absolute http(s) URLs without credentials
// (config is not secret: credentials belong in the encrypted headers).
func validateProviderURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("url must be an absolute http(s) URL")
	}
	if u.User != nil {
		return fmt.Errorf("url must not contain credentials: use the request headers")
	}
	return nil
}

// fetch performs the request and decodes the JSON response.
func (r *genericRunner) fetch(ctx context.Context) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, r.method, r.url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("invalid request: check the URL")
	}
	req.Header = r.headers.Clone()
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "InfraDash-DDoS/1")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("provider request failed: %s", describeRequestError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("the provider answered HTTP %d", resp.StatusCode)
	}
	body, err := readLimited(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading the provider response failed: %s", describeRequestError(err))
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("the provider response is not valid JSON")
	}
	return doc, nil
}

func (r *genericRunner) poll(ctx context.Context) (extractResult, error) {
	doc, err := r.fetch(ctx)
	if err != nil {
		return extractResult{}, err
	}
	return r.mapping.extract(doc, r.m.now().UTC())
}

// Test fetches and parses the endpoint without storing anything.
func (r *genericRunner) Test(ctx context.Context) (apitypes.OKMessage, error) {
	res, err := r.poll(ctx)
	if err != nil {
		return apitypes.OKMessage{OK: false, Message: err.Error()}, nil
	}
	active := 0
	for _, o := range res.Events {
		if o.Active {
			active++
		}
	}
	return apitypes.OKMessage{
		OK:      true,
		Message: fmt.Sprintf("Fetched %d attack(s), %d active, %d item(s) skipped", len(res.Events), active, res.Skipped),
		Details: map[string]any{"items": len(res.Events), "active": active, "skipped": res.Skipped, "truncated": res.Truncated},
	}, nil
}

// Sync polls and stores; active attacks no longer listed are ended (unless
// the response was truncated: unread items must not be ended).
func (r *genericRunner) Sync(ctx context.Context) (apitypes.OKMessage, error) {
	res, err := r.poll(ctx)
	if err != nil {
		return apitypes.OKMessage{}, err
	}
	out, err := r.m.store.Apply(ctx, r.id, Batch{
		Events:     res.Events,
		EndMissing: !res.Truncated,
		Protected:  protectedFromEvents(res.Events),
	})
	if err != nil {
		r.m.log.Error("ddos: store generic http sync", "integration_id", r.id, "err", err)
		return apitypes.OKMessage{}, fmt.Errorf("storing the attacks failed")
	}
	return apitypes.OKMessage{
		OK: true,
		Message: fmt.Sprintf("%d attack(s) read: %d started, %d updated, %d ended, %d skipped",
			out.Accepted, out.Started, out.Updated, out.Ended, res.Skipped+out.Rejected),
	}, nil
}
