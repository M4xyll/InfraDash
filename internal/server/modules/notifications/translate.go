package notifications

import (
	"context"
	"encoding/json"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

// busEvents are the bus event types the dispatcher subscribes to.
var busEvents = []string{
	events.AssetStatusChanged, events.MonitorStatusChanged, events.AgentConnectionChanged,
	events.DDoSEventStarted, events.DDoSEventEnded,
	events.StorageThreshold, events.BackupFailed,
}

// assetLookup resolves an asset's name and kind (agent events only carry ids).
type assetLookup func(ctx context.Context, assetID string) (name, kind string, err error)

// translate maps a bus event to a notification. ok is false for events that
// do not notify (unknown/maintenance transitions, malformed payloads...).
func translate(ctx context.Context, ev events.Event, lookup assetLookup) (*Message, bool) {
	at := ev.At.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	switch ev.Type {
	case events.AssetStatusChanged:
		if d, ok := decodeData[events.AssetStatusChangedData](ev.Data); ok {
			return assetStatusMessage(d, at)
		}
	case events.MonitorStatusChanged:
		if d, ok := decodeData[events.MonitorStatusChangedData](ev.Data); ok {
			return monitorStatusMessage(d, at)
		}
	case events.AgentConnectionChanged:
		if d, ok := decodeData[events.AgentConnectionChangedData](ev.Data); ok {
			name, kind := "", ""
			if lookup != nil && d.AssetID != "" {
				name, kind, _ = lookup(ctx, d.AssetID) // unnamed on failure: still notify
			}
			return agentMessage(d, name, kind, at), true
		}
	case events.DDoSEventStarted, events.DDoSEventEnded:
		return ddosMessage(ev.Type == events.DDoSEventStarted, ev.Data, at)
	case events.StorageThreshold:
		if d, ok := decodeData[events.StorageThresholdData](ev.Data); ok {
			return storageMessage(d, at), true
		}
	case events.BackupFailed:
		if d, ok := decodeData[events.BackupFailedData](ev.Data); ok {
			return backupMessage(d, at), true
		}
	}
	return nil, false
}

// decodeData accepts the payload as published (value or pointer) or any
// JSON-compatible representation of it.
func decodeData[T any](data any) (T, bool) {
	var zero T
	switch v := data.(type) {
	case nil:
		return zero, false
	case T:
		return v, true
	case *T:
		if v == nil {
			return zero, false
		}
		return *v, true
	}
	raw, ok := rawJSON(data)
	if !ok {
		return zero, false
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return zero, false
	}
	return out, true
}

// rawJSON returns data as JSON; []byte and json.RawMessage are taken verbatim.
func rawJSON(data any) (json.RawMessage, bool) {
	switch v := data.(type) {
	case nil:
		return nil, false
	case json.RawMessage:
		return v, json.Valid(v)
	case []byte:
		return json.RawMessage(v), json.Valid(v)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, false
	}
	return raw, true
}

// assetStatusMessage: to down → asset.down; to degraded → asset.degraded; to
// up from down/degraded → asset.up. Transitions to unknown or maintenance,
// and first-time "up", are not worth a notification.
func assetStatusMessage(d events.AssetStatusChangedData, at time.Time) (*Message, bool) {
	m := &Message{
		Subject: "asset:" + d.AssetID,
		Detail:  d.Reason,
		Link:    "/assets/" + d.AssetID,
		Data:    d,
		At:      at,
	}
	name := orFallback(d.Name, "asset "+shortID(d.AssetID))
	switch {
	case d.To == "down":
		m.Event, m.Severity, m.Emoji, m.Title = EventAssetDown, sevCritical, "🔴", name+" is DOWN"
	case d.To == "degraded":
		m.Event, m.Severity, m.Emoji, m.Title = EventAssetDegraded, sevWarning, "🟠", name+" is DEGRADED"
	case d.To == "up" && (d.From == "down" || d.From == "degraded"):
		m.Event, m.Severity, m.Emoji, m.Title = EventAssetUp, sevOK, "🟢", name+" is UP"
	default:
		return nil, false
	}
	m.Fields = []field{{kindLabel(d.Kind), name}, {"Previous status", orFallback(d.From, "unknown")}}
	return m, true
}

// monitorStatusMessage: to down → monitor.down; down → up → monitor.up.
func monitorStatusMessage(d events.MonitorStatusChangedData, at time.Time) (*Message, bool) {
	name := orFallback(d.Name, shortID(d.MonitorID))
	m := &Message{
		Subject: "monitor:" + d.MonitorID,
		Link:    "/monitoring/" + d.MonitorID,
		Data:    d,
		At:      at,
	}
	switch {
	case d.To == "down":
		m.Event, m.Severity, m.Emoji, m.Title = EventMonitorDown, sevCritical, "🔴", "Monitor "+name+" is DOWN"
		m.Detail = d.Error
	case d.To == "up" && d.From == "down":
		m.Event, m.Severity, m.Emoji, m.Title = EventMonitorUp, sevOK, "🟢", "Monitor "+name+" is UP"
	default:
		return nil, false
	}
	m.Fields = []field{{"Monitor", name}, {"Previous status", orFallback(d.From, "unknown")}}
	return m, true
}

// agentData is the webhook data of agent events (enriched with the asset).
type agentData struct {
	AgentID   string `json:"agent_id"`
	AssetID   string `json:"asset_id"`
	AssetName string `json:"asset_name"`
	AssetKind string `json:"asset_kind"`
	Online    bool   `json:"online"`
}

func agentMessage(d events.AgentConnectionChangedData, assetName, assetKind string, at time.Time) *Message {
	name := orFallback(assetName, "asset "+shortID(d.AssetID))
	m := &Message{
		Subject: "agent:" + orFallback(d.AgentID, d.AssetID),
		Link:    "/assets/" + d.AssetID,
		Data:    agentData{AgentID: d.AgentID, AssetID: d.AssetID, AssetName: assetName, AssetKind: assetKind, Online: d.Online},
		Fields:  []field{{kindLabel(assetKind), name}},
		At:      at,
	}
	if d.Online {
		m.Event, m.Severity, m.Emoji, m.Title = EventAgentOnline, sevOK, "🟢", "Agent on "+name+" is ONLINE"
		m.Detail = "reports are coming in again"
	} else {
		m.Event, m.Severity, m.Emoji, m.Title = EventAgentOffline, sevCritical, "🔴", "Agent on "+name+" is OFFLINE"
		m.Detail = "no report received recently"
	}
	return m
}

func storageMessage(d events.StorageThresholdData, at time.Time) *Message {
	what, link := "Storage pool", "/storage/pools/"+d.PoolID
	if d.Kind == "backup_target" {
		what, link = "Backup target", "/backups"
	}
	name := orFallback(d.Name, shortID(d.PoolID))
	sev, emoji := sevWarning, "🟠"
	if d.UsagePct >= 95 {
		sev, emoji = sevCritical, "🔴"
	}
	return &Message{
		Event:    EventStorageThreshold,
		Subject:  "storage:" + d.Kind + ":" + d.PoolID,
		Severity: sev,
		Emoji:    emoji,
		Title:    what + " " + name + " is " + formatPercent(d.UsagePct) + " full",
		Fields:   []field{{what, name}, {"Usage", formatPercent(d.UsagePct)}},
		Link:     link,
		Data:     d,
		At:       at,
	}
}

func backupMessage(d events.BackupFailedData, at time.Time) *Message {
	name := orFallback(d.Name, shortID(d.JobID))
	fields := []field{{"Job", name}}
	if d.TargetName != "" {
		fields = append(fields, field{"Target", d.TargetName})
	}
	if d.AssetName != "" {
		fields = append(fields, field{"Asset", d.AssetName})
	}
	return &Message{
		Event:    EventBackupFailed,
		Subject:  "backup:" + d.JobID,
		Severity: sevCritical,
		Emoji:    "🔴",
		Title:    "Backup " + name + " FAILED",
		Detail:   d.Message,
		Fields:   fields,
		Link:     "/backups",
		Data:     d,
		At:       at,
	}
}
