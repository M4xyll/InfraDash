package ddos

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
)

// Configuration checks run by the integrations API when an integration is
// created or updated (TypeDef.Validate). They reuse the parsers of the
// runners so that a malformed header line, path or block is rejected with a
// 422 instead of only surfacing at the first test or sync. Presence is the
// generic validation's job: empty values are skipped here.

// genericPathKeys are the dot-path fields of the generic HTTP provider.
var genericPathKeys = []string{
	"items_path", "id_field", "ip_field", "status_field", "started_field",
	"ended_field", "vector_field", "bps_field", "pps_field",
}

const pathSyntaxHelp = "is not a valid path (use dot notation such as data.attacks or items[0].ip)"

func validateWebhookConfig(inst *integrationsapi.Instance) []integrationsapi.ConfigError {
	s := inst.Secret(webhookSecretKey)
	if s != "" && utf8.RuneCountInString(s) < minWebhookSecretLen {
		return []integrationsapi.ConfigError{{
			Field:   webhookSecretKey,
			Message: fmt.Sprintf("must be at least %d characters (use a random value)", minWebhookSecretLen),
		}}
	}
	return nil
}

func validateGenericConfig(inst *integrationsapi.Instance) []integrationsapi.ConfigError {
	var errs []integrationsapi.ConfigError
	add := func(field, msg string) {
		errs = append(errs, integrationsapi.ConfigError{Field: field, Message: msg})
	}
	if err := validateProviderURL(strings.TrimSpace(inst.String("url"))); err != nil {
		add("url", err.Error())
	}
	// Messages cite line numbers only: header values are secrets.
	if _, err := parseHeaderLines(inst.Secret("headers")); err != nil {
		add("headers", err.Error())
	}
	pathsOK := true
	for _, key := range genericPathKeys {
		if _, err := parseDotPath(inst.String(key)); err != nil {
			add(key, pathSyntaxHelp)
			pathsOK = false
		}
	}
	for _, key := range []string{"bps_unit", "pps_unit"} {
		if v := inst.String(key); v != "" {
			if _, ok := rateScale(v); !ok {
				add(key, "must be one of bps, kbps, mbps, gbps")
			}
		}
	}
	// The remaining rule spans fields (an attack needs an identity).
	if pathsOK {
		if _, err := compileMapping(genericConfigOf(inst)); err != nil {
			add("id_field", err.Error())
		}
	}
	return errs
}

func validateOVHConfig(inst *integrationsapi.Instance) []integrationsapi.ConfigError {
	if _, err := normalizeOVHBlocks(inst.StringList("ip_blocks")); err != nil {
		return []integrationsapi.ConfigError{{Field: "ip_blocks", Message: err.Error()}}
	}
	return nil
}
