package notifications

import (
	"context"
	"errors"
	"time"
)

// loadEnabledChannels feeds the channel cache. Channels whose secrets cannot
// be decrypted (secret key rotated) are skipped with a warning.
func (m *Module) loadEnabledChannels(ctx context.Context) ([]*runtimeChannel, error) {
	rows, err := listChannels(ctx, m.pool, true)
	if err != nil {
		return nil, err
	}
	out := make([]*runtimeChannel, 0, len(rows))
	for _, x := range rows {
		sec, err := openSecrets(m.box, x.ID, x.SecretEnc)
		if err != nil {
			m.log.Warn("notifications: skipping channel with undecryptable secrets", "channel_id", x.ID)
			continue
		}
		out = append(out, toRuntime(x, sec))
	}
	return out, nil
}

func toRuntime(x channelRecord, sec map[string]string) *runtimeChannel {
	evs := make(map[string]bool, len(x.Events))
	for _, e := range x.Events {
		evs[e] = true
	}
	return &runtimeChannel{ID: x.ID, Name: x.Name, Type: x.Type, Config: x.Config, Secrets: sec, Events: evs}
}

// deliverJob is the worker body: send with retries, then record the outcome.
func (m *Module) deliverJob(ctx context.Context, j job) {
	err := m.sender.send(ctx, j.ch, j.msg, m.instance(), deliveryAttempts)
	if ctx.Err() != nil {
		return // shutting down: the outcome says nothing about the channel
	}
	m.recordDelivery(ctx, j.ch.ID, err)
	if err != nil {
		// err is a deliveryError: no URL, no token, no response body.
		m.log.Warn("notifications: delivery failed",
			"channel_id", j.ch.ID, "type", j.ch.Type, "event", j.msg.Event, "err", err.Error())
	}
}

// recordDelivery updates last_sent_at or last_error.
func (m *Module) recordDelivery(ctx context.Context, id string, sendErr error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var err error
	if sendErr == nil {
		err = markDelivered(ctx, m.pool, id, m.now().UTC())
	} else {
		err = markFailed(ctx, m.pool, id, truncate(sendErr.Error(), maxErrorLength))
	}
	if err != nil {
		m.log.Warn("notifications: cannot record delivery outcome", "channel_id", id, "err", err)
	}
}

// testChannel sends a sample message synchronously (single attempt, no
// damping) and reports the outcome. Disabled channels can be tested too.
// The handler rate-limits calls per channel.
func (m *Module) testChannel(ctx context.Context, id string) (testResult, error) {
	x, err := getChannel(ctx, m.pool, id, false)
	if err != nil {
		return testResult{}, err
	}
	res := testResult{OK: true, Message: "Test notification sent"}
	sec, err := openSecrets(m.box, x.ID, x.SecretEnc)
	if err != nil {
		res = testResult{Message: errMissingSecret.Error()}
	} else {
		inst := m.instance()
		sendErr := m.sender.send(ctx, toRuntime(x, sec), testMessage(x.Name, inst, m.now().UTC()), inst, 1)
		if errors.Is(ctx.Err(), context.Canceled) {
			return testResult{}, ctx.Err()
		}
		m.recordDelivery(ctx, x.ID, sendErr)
		if sendErr != nil {
			res = testResult{Message: "Delivery failed: " + sendErr.Error()}
		}
	}
	m.auditChannel(ctx, "notification.channel.test", x.ID, !res.OK, map[string]any{
		"name": x.Name, "type": x.Type, "ok": res.OK,
	})
	return res, nil
}
