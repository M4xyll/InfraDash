package notifications

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

const channelSelect = `
	SELECT id, name, type, config, secret_enc, events, enabled, last_sent_at, last_error,
	       created_at, updated_at
	  FROM notification_channels`

func scanChannel(row pgx.Row) (channelRecord, error) {
	var x channelRecord
	err := row.Scan(&x.ID, &x.Name, &x.Type, &x.Config, &x.SecretEnc, &x.Events, &x.Enabled,
		&x.LastSentAt, &x.LastError, &x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return channelRecord{}, err
	}
	if x.Config == nil {
		x.Config = map[string]any{}
	}
	if x.Events == nil {
		x.Events = []string{}
	}
	if x.LastSentAt != nil {
		t := x.LastSentAt.UTC()
		x.LastSentAt = &t
	}
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return x, nil
}

// listChannels returns channels ordered by name (enabled ones only when
// enabledOnly).
func listChannels(ctx context.Context, q db.Querier, enabledOnly bool) ([]channelRecord, error) {
	rows, err := q.Query(ctx, channelSelect+` WHERE (NOT $1 OR enabled) ORDER BY lower(name), id`, enabledOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []channelRecord{}
	for rows.Next() {
		x, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func errChannelNotFound() error { return httpx.NotFound("Notification channel") }

// getChannel loads one channel, optionally locking the row for update.
func getChannel(ctx context.Context, q db.Querier, id string, forUpdate bool) (channelRecord, error) {
	sql := channelSelect + ` WHERE id = $1`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	x, err := scanChannel(q.QueryRow(ctx, sql, id))
	if db.IsNoRows(err) {
		return channelRecord{}, errChannelNotFound()
	}
	return x, err
}

func insertChannel(ctx context.Context, q db.Querier, x *channelRecord) error {
	_, err := q.Exec(ctx, `
		INSERT INTO notification_channels (id, name, type, config, secret_enc, events, enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		x.ID, x.Name, x.Type, x.Config, x.SecretEnc, x.Events, x.Enabled)
	return mapChannelConflict(err)
}

// updateChannel rewrites the user-editable columns of a channel.
func updateChannel(ctx context.Context, q db.Querier, x *channelRecord) error {
	_, err := q.Exec(ctx, `
		UPDATE notification_channels
		   SET name = $2, type = $3, config = $4, secret_enc = $5, events = $6, enabled = $7,
		       updated_at = now()
		 WHERE id = $1`,
		x.ID, x.Name, x.Type, x.Config, x.SecretEnc, x.Events, x.Enabled)
	return mapChannelConflict(err)
}

// deleteChannel removes a channel and returns its name and type.
func deleteChannel(ctx context.Context, q db.Querier, id string) (name, typ string, err error) {
	err = q.QueryRow(ctx, `DELETE FROM notification_channels WHERE id = $1 RETURNING name, type`, id).
		Scan(&name, &typ)
	if db.IsNoRows(err) {
		return "", "", errChannelNotFound()
	}
	return name, typ, err
}

// markDelivered records a successful delivery. updated_at is left alone: it
// tracks configuration changes, not traffic.
func markDelivered(ctx context.Context, q db.Querier, id string, at time.Time) error {
	_, err := q.Exec(ctx, `UPDATE notification_channels SET last_sent_at = $2, last_error = '' WHERE id = $1`, id, at)
	return err
}

// markFailed records the last delivery error.
func markFailed(ctx context.Context, q db.Querier, id, msg string) error {
	_, err := q.Exec(ctx, `UPDATE notification_channels SET last_error = $2 WHERE id = $1`, id, msg)
	return err
}

// lookupAsset returns the name and kind of an asset.
func lookupAsset(ctx context.Context, q db.Querier, assetID string) (name, kind string, err error) {
	err = q.QueryRow(ctx, `SELECT name, kind FROM assets WHERE id = $1`, assetID).Scan(&name, &kind)
	return name, kind, err
}

// mapChannelConflict turns the case-insensitive name index violation into a 409.
func mapChannelConflict(err error) error {
	if err != nil && db.IsUniqueViolation(err) && db.ConstraintName(err) == "notification_channels_name_key" {
		return httpx.Conflict("A notification channel with this name already exists").WithCause(err)
	}
	return err
}
