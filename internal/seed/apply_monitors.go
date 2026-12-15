package seed

import (
	"context"
	"fmt"
)

// seedMonitors creates the active checks. They are created enabled: the
// server starts checking them right away (see Monitor for their targets).
func (s *Seeder) seedMonitors(ctx context.Context) error {
	for _, m := range s.P.Monitors {
		body := map[string]any{
			"asset_id": s.idPtr(m.Asset), "name": m.Name, "type": m.Type, "target": m.Target,
			"interval_seconds": m.Interval, "timeout_ms": m.Timeout, "failure_threshold": m.Threshold, "enabled": true,
		}
		switch m.Type {
		case "tcp":
			body["port"] = m.Port
		case "http":
			body["http_method"], body["expected_status"], body["http_keyword"] = m.Method, m.Expected, m.Keyword
			body["verify_tls"] = m.VerifyTLS
		}
		var out idRef
		if err := s.post(ctx, "/monitors", body, &out); err != nil {
			return fmt.Errorf("monitor %s: %w", m.Name, err)
		}
		s.ids[m.Key] = out.ID
	}
	return nil
}
