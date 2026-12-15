package seed

import (
	"context"
	"fmt"
)

// webhookIntegrationName names the demo anti-DDoS integration.
const webhookIntegrationName = "Edge scrubbing (webhook)"

// seedDDoS declares a ddos_webhook integration, tests it (a webhook
// integration stays "pending" until tested), then replays 30 days of attack
// notifications through the signed public endpoint, as a provider would.
func (s *Seeder) seedDDoS(ctx context.Context) error {
	if s.St.WebhookSecret == "" {
		s.St.WebhookSecret = RandomSecret(40)
	}
	var integ apiIntegration
	if err := s.post(ctx, "/integrations", map[string]any{
		"type": "ddos_webhook", "name": webhookIntegrationName, "config": map[string]any{},
		"secrets": map[string]string{"signing_secret": s.St.WebhookSecret}, "enabled": true,
	}, &integ); err != nil {
		return err
	}
	s.St.WebhookID = integ.ID
	var test struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	if err := s.post(ctx, "/integrations/"+integ.ID+"/test", nil, &test); err != nil {
		return err
	}
	if !test.OK {
		return fmt.Errorf("integration test failed: %s", test.Message)
	}
	n, err := NewWebhookSender(s.C.BaseURL(), integ.ID, s.St.WebhookSecret).Send(ctx, s.P.HistoryEvents(s.Now))
	if err != nil {
		return err
	}
	s.Log("  %d attack notifications accepted", n)
	return nil
}
