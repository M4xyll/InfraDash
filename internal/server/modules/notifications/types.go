package notifications

// Channel types (notification_channels.type, docs/api.md §7 NotificationType).
const (
	TypeWebhook  = "webhook"
	TypeDiscord  = "discord"
	TypeSlack    = "slack"
	TypeTelegram = "telegram"
	TypeEmail    = "email"
)

// channelTypes lists the accepted channel types (validation order).
var channelTypes = []string{TypeWebhook, TypeDiscord, TypeSlack, TypeTelegram, TypeEmail}

// Notification events a channel can subscribe to (docs/api.md §7
// NotificationEvent).
const (
	EventAssetDown        = "asset.down"
	EventAssetUp          = "asset.up"
	EventAssetDegraded    = "asset.degraded"
	EventMonitorDown      = "monitor.down"
	EventMonitorUp        = "monitor.up"
	EventAgentOffline     = "agent.offline"
	EventAgentOnline      = "agent.online"
	EventDDoSStarted      = "ddos.started"
	EventDDoSEnded        = "ddos.ended"
	EventStorageThreshold = "storage.threshold"
	EventBackupFailed     = "backup.failed"
)

// notificationEvents is the canonical order: stored event lists are
// normalised to it so responses are stable whatever the request order.
var notificationEvents = []string{
	EventAssetDown, EventAssetUp, EventAssetDegraded,
	EventMonitorDown, EventMonitorUp,
	EventAgentOffline, EventAgentOnline,
	EventDDoSStarted, EventDDoSEnded,
	EventStorageThreshold, EventBackupFailed,
}

// Pseudo-events used in outgoing messages only; never subscribable.
const (
	eventTest    = "test"
	eventSummary = "summary"
)

// Config and secret keys.
const (
	keyURL           = "url"
	keySigningSecret = "signing_secret"
	keyWebhookURL    = "webhook_url"
	keyBotToken      = "bot_token"
	keyChatID        = "chat_id"
	keySMTPHost      = "host"
	keySMTPPort      = "port"
	keySMTPUsername  = "username"
	keyEmailFrom     = "from"
	keyEmailTo       = "to"
	keySMTPPassword  = "password"
)

// keySpec declares one accepted config or secret key.
type keySpec struct {
	name     string
	required bool
}

// typeSpec declares the config and secret keys accepted by a channel type.
// Anything else is rejected so typos never silently disable a channel.
type typeSpec struct {
	config  []keySpec
	secrets []keySpec
}

var typeSpecs = map[string]typeSpec{
	TypeWebhook: {secrets: []keySpec{{keyURL, true}, {keySigningSecret, false}}},
	TypeDiscord: {secrets: []keySpec{{keyWebhookURL, true}}},
	TypeSlack:   {secrets: []keySpec{{keyWebhookURL, true}}},
	TypeTelegram: {
		config:  []keySpec{{keyChatID, true}},
		secrets: []keySpec{{keyBotToken, true}},
	},
	TypeEmail: {
		config: []keySpec{
			{keySMTPHost, true},
			{keySMTPPort, false},
			{keySMTPUsername, false},
			{keyEmailFrom, true},
			{keyEmailTo, true},
		},
		secrets: []keySpec{{keySMTPPassword, false}},
	},
}

func (s typeSpec) hasSecret(key string) bool {
	for _, k := range s.secrets {
		if k.name == key {
			return true
		}
	}
	return false
}

func (s typeSpec) hasConfig(key string) bool {
	for _, k := range s.config {
		if k.name == key {
			return true
		}
	}
	return false
}
