-- +goose Up
-- Core platform: settings, identity, sessions, API tokens, audit.

CREATE TABLE settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE roles (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    permissions text[] NOT NULL DEFAULT '{}',
    is_system   boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX roles_name_key ON roles (lower(name));

CREATE TABLE users (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email                text NOT NULL,
    username             text NOT NULL,
    display_name         text NOT NULL DEFAULT '',
    password_hash        text NOT NULL,
    role_id              uuid NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    is_active            boolean NOT NULL DEFAULT true,
    totp_secret_enc      bytea,                       -- AES-GCM encrypted; set during enrolment
    totp_enabled         boolean NOT NULL DEFAULT false,
    recovery_codes_hash  bytea[] NOT NULL DEFAULT '{}', -- sha256 of unused recovery codes
    failed_login_count   integer NOT NULL DEFAULT 0,
    locked_until         timestamptz,
    must_change_password boolean NOT NULL DEFAULT false,
    locale               text NOT NULL DEFAULT 'en',
    last_login_at        timestamptz,
    password_changed_at  timestamptz NOT NULL DEFAULT now(),
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));
CREATE UNIQUE INDEX users_username_key ON users (lower(username));
CREATE INDEX users_role_idx ON users (role_id);

CREATE TABLE sessions (
    token_hash   bytea PRIMARY KEY,                   -- sha256(session token); token itself never stored
    id           uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE, -- public identifier (list/revoke)
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf_token   text NOT NULL,
    mfa_pending  boolean NOT NULL DEFAULT false,      -- password verified, TOTP not yet
    ip           inet,
    user_agent   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL                 -- absolute expiry; idle expiry checked from last_seen_at
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

CREATE TABLE api_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         text NOT NULL,
    kind         text NOT NULL DEFAULT 'api' CHECK (kind IN ('api', 'kiosk')),
    token_prefix text NOT NULL,                       -- first 12 chars, for display
    token_hash   bytea NOT NULL UNIQUE,               -- sha256(full token)
    permissions  text[] NOT NULL DEFAULT '{}',
    expires_at   timestamptz,
    last_used_at timestamptz,
    last_used_ip inet,
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_tokens_user_idx ON api_tokens (user_id);

CREATE TABLE audit_logs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    actor_type  text NOT NULL CHECK (actor_type IN ('user', 'api_token', 'agent', 'system', 'anonymous')),
    actor_id    text NOT NULL DEFAULT '',
    actor_label text NOT NULL DEFAULT '',
    action      text NOT NULL,                        -- e.g. "asset.create", "auth.login"
    target_type text NOT NULL DEFAULT '',
    target_id   text NOT NULL DEFAULT '',
    ip          inet,
    success     boolean NOT NULL DEFAULT true,
    metadata    jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX audit_logs_time_idx ON audit_logs (occurred_at DESC);
CREATE INDEX audit_logs_actor_idx ON audit_logs (actor_type, actor_id);
CREATE INDEX audit_logs_target_idx ON audit_logs (target_type, target_id);
CREATE INDEX audit_logs_action_idx ON audit_logs (action);

-- System roles. Permission catalog: internal/server/identity/permissions.go
INSERT INTO roles (name, description, permissions, is_system) VALUES
('admin', 'Full access to everything', ARRAY['*'], true),
('operator', 'Manage infrastructure, no user or security administration', ARRAY[
    'overview:read',
    'assets:read', 'assets:write',
    'ipam:read', 'ipam:write',
    'storage:read', 'storage:write',
    'monitoring:read', 'monitoring:write',
    'metrics:read',
    'topology:read', 'topology:write',
    'agents:read', 'agents:write',
    'integrations:read',
    'ddos:read',
    'settings:read'
], true),
('viewer', 'Read-only access to infrastructure', ARRAY[
    'overview:read',
    'assets:read',
    'ipam:read',
    'storage:read',
    'monitoring:read',
    'metrics:read',
    'topology:read',
    'agents:read',
    'integrations:read',
    'ddos:read'
], true);

-- +goose Down
DROP TABLE audit_logs;
DROP TABLE api_tokens;
DROP TABLE sessions;
DROP TABLE users;
DROP TABLE roles;
DROP TABLE settings;
