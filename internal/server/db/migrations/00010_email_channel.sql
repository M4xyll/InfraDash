-- +goose Up
-- Email (SMTP) notification channels.
ALTER TABLE notification_channels DROP CONSTRAINT notification_channels_type_check;
ALTER TABLE notification_channels
    ADD CONSTRAINT notification_channels_type_check
    CHECK (type IN ('webhook', 'discord', 'slack', 'telegram', 'email'));

-- +goose Down
ALTER TABLE notification_channels DROP CONSTRAINT notification_channels_type_check;
ALTER TABLE notification_channels
    ADD CONSTRAINT notification_channels_type_check
    CHECK (type IN ('webhook', 'discord', 'slack', 'telegram'));
DELETE FROM notification_channels WHERE type = 'email';
