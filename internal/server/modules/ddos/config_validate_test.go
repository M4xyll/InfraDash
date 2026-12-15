package ddos

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/integrationsapi"
)

// configErrors flattens validation results to field -> message.
func configErrors(errs []integrationsapi.ConfigError) map[string]string {
	out := map[string]string{}
	for _, e := range errs {
		out[e.Field] = e.Message
	}
	return out
}

func TestValidateWebhookConfig(t *testing.T) {
	inst := func(secret string) *integrationsapi.Instance {
		return &integrationsapi.Instance{Secrets: map[string]string{webhookSecretKey: secret}}
	}
	if got := configErrors(validateWebhookConfig(inst("short"))); !strings.Contains(got[webhookSecretKey], "at least 16") {
		t.Fatalf("short secret: %v", got)
	}
	// Absent (not sent and unreadable) secrets are the generic check's job.
	for _, ok := range []string{"", strings.Repeat("é", minWebhookSecretLen)} {
		if errs := validateWebhookConfig(inst(ok)); len(errs) != 0 {
			t.Fatalf("%q rejected: %v", ok, errs)
		}
	}
}

func TestValidateGenericConfig(t *testing.T) {
	base := func() *integrationsapi.Instance {
		return &integrationsapi.Instance{
			Config:  map[string]any{"url": "https://api.example.net/attacks", "method": "GET", "items_path": "data.attacks"},
			Secrets: map[string]string{"headers": "Authorization: Bearer secret-token-value\n# comment\n"},
		}
	}
	if errs := validateGenericConfig(base()); len(errs) != 0 {
		t.Fatalf("valid configuration rejected: %v", errs)
	}
	// Defaults apply to absent keys, so an empty mapping is valid too.
	if errs := validateGenericConfig(&integrationsapi.Instance{Config: map[string]any{"url": "http://10.0.0.5/a"}}); len(errs) != 0 {
		t.Fatalf("defaults rejected: %v", errs)
	}

	cases := []struct {
		name   string
		mutate func(*integrationsapi.Instance)
		want   map[string]string // field -> message fragment
	}{
		{"credentials in url", func(i *integrationsapi.Instance) { i.Config["url"] = "https://u:p@api.example.net/" },
			map[string]string{"url": "credentials"}},
		{"malformed header", func(i *integrationsapi.Instance) { i.Secrets["headers"] = "X-Ok: 1\nsecret-without-colon" },
			map[string]string{"headers": "line 2"}},
		{"forbidden header", func(i *integrationsapi.Instance) { i.Secrets["headers"] = "Host: evil.example" },
			map[string]string{"headers": "cannot be set"}},
		{"bad paths", func(i *integrationsapi.Instance) {
			i.Config["items_path"] = "a..b"
			i.Config["id_field"] = "x[y"
		}, map[string]string{"items_path": "dot notation", "id_field": "dot notation"}},
		{"no identity", func(i *integrationsapi.Instance) {
			i.Config["id_field"] = ""
			i.Config["started_field"] = " "
		}, map[string]string{"id_field": "started_field"}},
	}
	for _, tc := range cases {
		inst := base()
		tc.mutate(inst)
		got := configErrors(validateGenericConfig(inst))
		if len(got) != len(tc.want) {
			t.Errorf("%s: got %v, want fields %v", tc.name, got, tc.want)
			continue
		}
		for field, frag := range tc.want {
			if !strings.Contains(got[field], frag) {
				t.Errorf("%s: %s = %q, want it to mention %q", tc.name, field, got[field], frag)
			}
		}
		for _, msg := range got {
			for _, leak := range []string{"without-colon", "secret-token-value", "evil.example"} {
				if strings.Contains(msg, leak) {
					t.Errorf("%s: message quotes a header line: %q", tc.name, msg)
				}
			}
		}
	}
}

func TestValidateOVHConfig(t *testing.T) {
	inst := func(blocks ...string) *integrationsapi.Instance {
		return &integrationsapi.Instance{Config: map[string]any{"ip_blocks": blocks}}
	}
	if errs := validateOVHConfig(inst()); len(errs) != 0 {
		t.Fatalf("no blocks (whole account) rejected: %v", errs)
	}
	if errs := validateOVHConfig(inst("203.0.113.0/24", "198.51.100.7")); len(errs) != 0 {
		t.Fatalf("valid blocks rejected: %v", errs)
	}
	got := configErrors(validateOVHConfig(inst("203.0.113.0/24", "not-a-cidr")))
	if !reflect.DeepEqual(got, map[string]string{"ip_blocks": `"not-a-cidr" is not an IP address or CIDR block`}) {
		t.Fatalf("invalid block: %v", got)
	}
	many := make([]string, 0, maxOVHBlocks+1)
	for i := range maxOVHBlocks + 1 {
		many = append(many, fmt.Sprintf("203.0.%d.0/24", i))
	}
	if got := configErrors(validateOVHConfig(inst(many...))); !strings.Contains(got["ip_blocks"], "at most") {
		t.Fatalf("too many blocks: %v", got)
	}
}
