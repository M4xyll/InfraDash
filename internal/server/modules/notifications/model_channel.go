package notifications

import "time"

// Channel is the API shape of a notification channel (docs/api.md §7).
// Secret values are never returned: SecretFieldsSet names the keys holding one.
type Channel struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Type            string         `json:"type"`
	Config          map[string]any `json:"config"`
	SecretFieldsSet []string       `json:"secret_fields_set"`
	Events          []string       `json:"events"`
	Enabled         bool           `json:"enabled"`
	LastSentAt      *time.Time     `json:"last_sent_at"`
	LastError       string         `json:"last_error"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

// createRequest is the body of POST /notifications/channels.
type createRequest struct {
	Name    string            `json:"name"`
	Type    string            `json:"type"`
	Config  map[string]any    `json:"config"`
	Secrets map[string]string `json:"secrets"`
	Events  []string          `json:"events"`
	Enabled *bool             `json:"enabled"`
}

// patchRequest is the body of PATCH /notifications/channels/{id}. nil means
// unchanged. Secrets: provided keys are replaced, missing keys kept, "" clears.
// Changing the type starts from empty config and secrets (they are per type).
type patchRequest struct {
	Name    *string           `json:"name"`
	Type    *string           `json:"type"`
	Config  *map[string]any   `json:"config"`
	Secrets map[string]string `json:"secrets"`
	Events  *[]string         `json:"events"`
	Enabled *bool             `json:"enabled"`
}

// channelRecord is a notification_channels row.
type channelRecord struct {
	ID         string
	Name       string
	Type       string
	Config     map[string]any
	SecretEnc  []byte
	Events     []string
	Enabled    bool
	LastSentAt *time.Time
	LastError  string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// runtimeChannel is a channel ready for delivery (decrypted secrets). It is
// shared read-only between the dispatcher and the workers.
type runtimeChannel struct {
	ID      string
	Name    string
	Type    string
	Config  map[string]any
	Secrets map[string]string
	Events  map[string]bool
}

// subscribed reports whether the channel wants event.
func (c *runtimeChannel) subscribed(event string) bool { return c.Events[event] }

// configString returns a string config value ("" when absent).
func (c *runtimeChannel) configString(key string) string {
	s, _ := c.Config[key].(string)
	return s
}

// testResult is the body of POST /notifications/channels/{id}/test.
type testResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}
