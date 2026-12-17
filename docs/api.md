# InfraDash REST API v1 — contract

Normative for the server modules **and** the web client (`web/src/api/types/*.ts`
mirror the types below exactly). Conventions are in `architecture.md` §3.

Notation: TypeScript-like. `?` = may be omitted in requests / is nullable in
responses (`null`, never omitted). `uuid`, `ts` (RFC 3339 UTC string), `ip` (string),
`cidr` (string). `List<T>` = `{ items: T[]; total: number; limit: number; offset: number }`.
`[perm]` = required permission (`identity` package). `public` = no auth.
Unless stated: create → `201` + resource, update → `200` + resource, delete → `204`.

Errors: `{ error: { code: ErrorCode; message: string; details?: Record<string,string> } }`
(`details` is **omitted** when there is none; when present it maps field names, dotted for
nested values such as `config.chat_id` or `secrets.url`, to a human-readable English message).

```ts
type ErrorCode = 'bad_request' | 'validation_failed' | 'unauthorized' | 'mfa_required'
  | 'forbidden' | 'not_found' | 'conflict' | 'rate_limited' | 'payload_too_large'
  | 'setup_required' | 'setup_completed' | 'invalid_token' | 'unsupported_protocol' | 'module_disabled'
  | 'internal';
```

Authentication: session cookie `infradash_session` (+ `X-CSRF-Token` header on
POST/PUT/PATCH/DELETE) **or** `Authorization: Bearer idt_…` (API/kiosk token, no CSRF).

### HTTP behaviour common to every route

| Status | Code | When |
|---|---|---|
| `400` | `bad_request` | Malformed JSON (or a value that cannot be decoded, e.g. a bad timestamp), empty body, several JSON values |
| `401` | `unauthorized` | No valid session or token |
| `403` | `forbidden` | Missing permission; cross-origin request (`Origin` / `Sec-Fetch-Site` check, message "Cross-origin request blocked"); API token on a session-only route ("This action requires an interactive session"); privilege-escalation guard (§2) |
| `403` | `mfa_required` | 2FA pending, or 2FA mandatory and not yet enrolled (§1) |
| `404` | `not_found` | Unknown resource, malformed path UUID, **or unknown route** under `/api` (always JSON, never the SPA) |
| `404` | `module_disabled` | Route of an optional module that is switched off ("The <name> module is disabled", see *Optional modules* in §2); checked after authentication, before the permission |
| `405` | `bad_request` | Known route, wrong method; `Allow` lists the routed methods |
| `409` | `conflict` | Uniqueness, state or concurrency conflicts |
| `413` | `payload_too_large` | Body above the limit: 1 MiB by default, 2 MiB for topology layouts, 256 KiB for the DDoS webhook, 4 MiB decompressed for agent reports |
| `415` | `bad_request` | `Content-Type` present and not `application/json` |
| `422` | `validation_failed` | Field validation (`details` per field), **unknown JSON fields**, unknown `sort` values or malformed filters |
| `429` | `rate_limited` | Rate limit; `Retry-After` (seconds) is always set |
| `503` | `internal` | The request exceeded the 30 s API time budget ("The operation timed out"); server shutting down (realtime) |
| `500` | `internal` | Anything else; the detail is logged with the request ID, never returned |

* Every response carries `X-Request-ID` (an incoming 1–64 character `[A-Za-z0-9_-]` value is
  kept, otherwise one is generated); server logs use the same ID.
* `sort` parameters accept the listed keys, optionally prefixed with `-` for descending;
  anything else is a `422`, never silently ignored.
* **Nullability exceptions** (property bags, where omitting keeps large payloads small):
  `TopoNode.data` / `TopoEdge.data` keys (§9), the optional `IntegrationField` keys
  (`default`, `options`, `help`, `placeholder`, §8) and the error `details` above are
  **omitted** when not applicable. Everywhere else the rule holds: nullable fields are
  `null`, never omitted, and lists are never `null`.
* CSRF also applies to the **public** routes (`/setup`, `/auth/login`, `/auth/logout`…):
  a request that carries a valid session cookie is cookie-authenticated wherever it goes
  and must present that session's `X-CSRF-Token`. Anonymous, bearer and MFA-pending
  requests are unaffected.

Common enums:

```ts
type AssetKind = 'server' | 'vm' | 'container';
type AssetStatus = 'up' | 'down' | 'degraded' | 'unknown' | 'maintenance' | 'monitoring_off';
type Source = 'manual' | 'agent' | 'proxmox';
type TimeRange = '1h' | '6h' | '24h' | '7d' | '30d';
```

---

## 1. System, setup & authentication

### Health & version — public
* `GET /healthz` → `{ status: 'ok' }` (liveness: never touches the database)
* `GET /readyz` → `{ status: 'ok' }` or `503 { status: 'unavailable' }` (DB ping, 2 s budget)
* Both also answer `HEAD`. These two live at the root, not under `/api/v1`, and are not
  subject to the API middlewares.
* `GET /api/v1/version` → `{ version: string }`

### Setup — public (only while no user exists)
* `GET /api/v1/setup/status` → `{ needs_setup: boolean; version: string }`
* `POST /api/v1/setup` body `{ setup_token: string; email: string; username: string; display_name: string; password: string; instance_name: string; locale: 'en'|'fr' }`
  → `201 Me` (+ session cookie). `409 setup_completed` if a user exists,
  `401 invalid_token` on wrong setup token (rate limited 5/min/IP). Creates the user
  with role `admin`, sets setting `instance.name`. The setup token is printed in the server
  log at start-up while no user exists (or set with `INFRADASH_SETUP_TOKEN`).

### In-app updates
Available only when the optional update sidecar is deployed (see deployment.md §9);
otherwise the endpoints answer as described below and the UI hides the controls.
All routes require `settings:write`.

* `GET /api/v1/updates/status` → `{ enabled: boolean; version: string; image: string }`.
  `enabled` is false when `INFRADASH_UPDATER_URL`/`INFRADASH_UPDATER_TOKEN` are unset
  (the response is still 200).
* `POST /api/v1/updates/apply` body `{ version: string; force?: boolean }`
  (version like `3.2.0` or `v3.2.0`) → `202 { job_id: string }`. The sidecar pins
  `image:version` in `deploy/.env`, pulls the image and recreates the service.
  Errors: `422` on a malformed version; `409` when the requested version is older
  than (or equal to) the running one unless `force` is true, when updates are not
  configured, or when another update is already running; audit entry `server.update`.
* `GET /api/v1/updates/jobs/{id}` → `{ id: string; image: string; status: 'running'|'done'|'failed'; log: string[]; error?: string; started_at: ts; finished_at?: ts }`.
  `404` for an unknown id; `503 { code: 'updater_unavailable' }` while the sidecar is
  unreachable — expected during the restart, clients keep polling until the job
  terminates or the target version shows up at `GET /api/v1/version`.

### Auth
```ts
interface RoleRef { id: uuid; name: string }
interface User {
  id: uuid; email: string; username: string; display_name: string;
  role: RoleRef; is_active: boolean; totp_enabled: boolean; locale: 'en'|'fr';
  must_change_password: boolean; last_login_at: ts?; created_at: ts; updated_at: ts;
}
interface Me {
  user: User;
  permissions: string[];          // effective; ['*'] for admins
  csrf_token: string;             // send as X-CSRF-Token
  session_expires_at: ts?;        // null for bearer tokens
  auth_method: 'session' | 'api_token';
  must_setup_2fa: boolean;        // security.require_2fa is on and the user has no TOTP yet
}
interface Session { id: uuid; ip: ip?; user_agent: string; created_at: ts; last_seen_at: ts; expires_at: ts; current: boolean }
```
* `POST /api/v1/auth/login` public, body `{ login: string /* email or username */; password: string }`
  → `200 { mfa_required: false; me: Me }` or `200 { mfa_required: true; me: null }`
  (cookie set in both cases; with MFA pending the session only allows `/auth/2fa/verify`
  and `/auth/logout`). Failure → `401 unauthorized` (generic message). Rate limit
  10/min/IP; lockout after 5 failures (15 min, doubling, max 24 h).
* `POST /api/v1/auth/2fa/verify` body `{ code: string }` (TOTP or recovery code) → `Me` (session rotated).
  Rate limited 5/min/IP; after 5 wrong codes the pending session is destroyed (`401`) and the
  password must be entered again. TOTP codes cannot be replayed.
* `POST /api/v1/auth/logout` → `204` (CSRF-checked like every unsafe request)
* `GET /api/v1/auth/me` → `Me` (401 if not authenticated; `401 mfa_required` when MFA pending)
* `PATCH /api/v1/auth/me` body `{ display_name?: string; locale?: 'en'|'fr' }` → `Me`
* `POST /api/v1/auth/password` body `{ current_password: string; new_password: string }` → `204` (other sessions revoked, `must_change_password` cleared)
* `POST /api/v1/auth/2fa/setup` → `{ secret: string; otpauth_url: string }` (pending until enabled; 409 if already enabled)
* `POST /api/v1/auth/2fa/enable` body `{ code: string }` → `{ recovery_codes: string[] /* 10, shown once */ }`
* `POST /api/v1/auth/2fa/disable` body `{ password: string; code: string }` → `204`
* `GET /api/v1/auth/sessions` → `{ items: Session[] }` (own)
* `DELETE /api/v1/auth/sessions/{id}` → `204` (own)

Password policy: 12–256 chars, not equal to username/email.

**Interactive session required.** `PATCH /auth/me`, `/auth/password`, `/auth/2fa/setup`,
`/auth/2fa/enable`, `/auth/2fa/disable`, `GET|DELETE /auth/sessions*` and `POST /tokens` (§2)
answer `403 forbidden` ("This action requires an interactive session") to API-token callers:
a token can read `GET /auth/me` but never change credentials or mint tokens.
`/auth/password`, `/auth/2fa/enable` and `/auth/2fa/disable` are also limited to 10/min per user.
Setting `security.require_2fa=true` → session users without TOTP get
`must_setup_2fa: true` in `Me`; the client redirects them to `/profile`, and the server
answers `403` with code `mfa_required` on every route except `GET/PATCH /auth/me`,
`/auth/logout`, `/auth/password`, `/auth/2fa/setup`, `/auth/2fa/enable`,
`/auth/sessions*`, `/settings/public`, `/permissions` until TOTP is enabled.

## 2. Users, roles, tokens, audit, settings

```ts
interface Role { id: uuid; name: string; description: string; permissions: string[]; is_system: boolean; user_count: number; created_at: ts; updated_at: ts }
interface Permission { key: string; group: string; description: string }
interface ApiToken {
  id: uuid; name: string; kind: 'api' | 'kiosk'; token_prefix: string; permissions: string[];
  user: { id: uuid; username: string };
  expires_at: ts?; last_used_at: ts?; last_used_ip: ip?; revoked_at: ts?; created_at: ts;
}
interface AuditEntry {
  id: number; occurred_at: ts; actor_type: 'user'|'api_token'|'agent'|'system'|'anonymous';
  actor_id: string; actor_label: string; action: string; target_type: string; target_id: string;
  ip: ip?; success: boolean; metadata: Record<string, unknown>;
}
```
* `GET /api/v1/users?q&role_id&is_active&sort&limit&offset` [users:read] → `List<User>`
  `sort` ∈ `username`, `email`, `display_name`, `created_at`, `last_login_at` (each optionally `-`-prefixed).
* `POST /api/v1/users` [users:write] `{ email; username; display_name; password; role_id; must_change_password?: boolean }` → `User`
* `GET /api/v1/users/{id}` [users:read] → `User`
* `PATCH /api/v1/users/{id}` [users:write] `{ email?; username?; display_name?; role_id?; is_active?; locale? }` → `User`
* `POST /api/v1/users/{id}/reset-password` [users:write] `{ new_password; must_change_password: boolean }` → `204` (sessions revoked)
* `POST /api/v1/users/{id}/reset-2fa` [users:write] → `204`
* `DELETE /api/v1/users/{id}` [users:write] → `204`
  Guards: cannot delete/deactivate yourself; cannot remove/demote/deactivate the last
  active user holding `*` (`409 conflict`).
  **Escalation guard** (`403 forbidden`, "This would grant or affect permissions you do not
  hold yourself"): a `users:write` holder can only assign roles, create or edit roles, and
  edit, reset (password, 2FA) or delete users whose permissions are a subset of their own.
* `GET /api/v1/roles` [users:read] → `{ items: Role[] }`
* `POST /api/v1/roles` [users:write] `{ name; description; permissions: string[] }` → `Role` (unknown permission → 422)
* `PATCH /api/v1/roles/{id}` [users:write] → `Role` (system roles: 409)
* `DELETE /api/v1/roles/{id}` [users:write] (system or in use: 409)
* `GET /api/v1/permissions` [authenticated] → `{ items: Permission[] }`
* `GET /api/v1/tokens?user_id` [authenticated; `user_id` of others needs users:read] → `{ items: ApiToken[] }`
* `POST /api/v1/tokens` [authenticated] `{ name: string; kind: 'api'|'kiosk'; permissions: string[]; expires_in_days?: number /* 1..3650, null = never */ }`
  → `201 { token: ApiToken; secret: string /* idt_…, shown once */; kiosk_url?: string /* "/tv#token=idt_…" for kiosk */ }`
  Permissions must be ⊆ caller's effective permissions (`403` otherwise); kiosk → forced
  `['overview:read']`. `kiosk_url` is `null` for `api` tokens.
  Tokens cannot create tokens: interactive session only (`403`).
* `DELETE /api/v1/tokens/{id}` [owner, or users:write] → `204` (revocation)
* `GET /api/v1/audit?actor_type&actor_id&action&target_type&target_id&success&from&to&limit&offset` [audit:read] → `List<AuditEntry>` (newest first)
  * `asset.update` entries carry `metadata.changes`: `{field: {from, to}}` for every modified field (long values truncated at 512 bytes; `parent_id`/`location_id` stay UUIDs) and `metadata.fields`: the sorted field names.

### Settings
```ts
interface Settings {
  'instance.name': string;                     // default "InfraDash"
  'instance.public_url': string;               // default "" (fallback: INFRADASH_PUBLIC_URL, then request host)
  'bandwidth.total_capacity_mbps': number;     // default 0 = sum of servers' capacities
  'realtime.update_ms': number;                // default 5000 (500..10000), cadence of realtime pushes
  'metrics.raw_retention_hours': number;       // default 48 (6..720)
  'metrics.rollup_retention_days': number;     // default 90 (7..1095)
  'monitoring.results_retention_days': number; // default 30 (1..365)
  'audit.retention_days': number;              // default 365 (30..3650)
  'security.session_idle_minutes': number;     // default 720 (5..10080)
  'security.session_max_hours': number;        // default 168 (1..2160)
  'security.require_2fa': boolean;             // default false
  'alerts.storage_warn_pct': number;           // default 85 (50..100)
  'alerts.bandwidth_warn_pct': number;         // default 80 (10..100)
  'energy.hourly_retention_days': number;      // default 730 (30..3650), hourly energy rows (§11)
  'features.backups': boolean;                 // default true  — optional modules, see below
  'features.ddos': boolean;                    // default true
  'features.energy': boolean;                  // default false
}
```
* `GET /api/v1/settings` [settings:read] → `Settings`
* `GET /api/v1/settings/public` [authenticated] → `{ 'instance.name': string; 'realtime.update_ms': number; 'alerts.storage_warn_pct': number; 'alerts.bandwidth_warn_pct': number; 'features.backups': boolean; 'features.ddos': boolean; 'features.energy': boolean }`
* `PATCH /api/v1/settings` [settings:write] body `Partial<Settings>` → `Settings` (unknown key / out of range → 422;
  `instance.public_url` must be an absolute http(s) URL or `""`, ≤ 512 characters)

#### Optional modules
Niche features are modules an administrator switches on or off with the `features.*` settings
(`settings:write`; public, so every client knows what to show). Switching a module off hides it
without deleting anything; switching it back on restores its data and configuration.

| Setting | Module | While off |
|---|---|---|
| `features.backups` | Backup targets & jobs (§5) | `/backups/*` → `404 module_disabled`; backup targets leave the topology graph and the search results, and raise no capacity warnings |
| `features.ddos` | Anti-DDoS (§8) | `/ddos/*` and `POST /api/hooks/ddos/{id}` → `404 module_disabled`; `ddos` integration types are hidden from `/integrations/types` and `/integrations`, their integrations answer `404 not_found` and are not synced |
| `features.energy` | Energy & costs (§11) | `/energy/*` → `404 module_disabled`; power sources are not polled |

`GET /overview` keeps its `backup` and `ddos` blocks whatever the switches: clients hide them.

### Realtime
* `POST /api/v1/realtime/ticket` [authenticated] → `{ ticket: string; expires_at: ts }`  (single use, valid 30 s; 30 tickets/min per user → `429`)
* `GET /api/v1/realtime/ws?ticket=…` WebSocket (see architecture.md §7). The `Origin` header
  is validated. Limits: 1000 connections per server (`503`), 20 per user (`429`); client
  messages ≤ 4 KiB, ≤ 16 topics each, about 5/s (burst 20) — beyond that the socket is
  closed with `1008`; unknown or malformed client messages are ignored. Slow clients whose
  queue overflows are closed with `1008`; every connection is closed with `1001` after
  55–65 min (and on shutdown) so permission changes apply: clients reconnect with a new ticket.

```ts
interface RealtimeMessage<T = unknown> { type: 'event'; topic: 'status'|'inventory'|'metrics'|'ddos'|'energy'; event: string; data: T; at: ts }
// payloads
interface AssetStatusChanged { asset_id: uuid; kind: AssetKind; name: string; from: AssetStatus; to: AssetStatus; reason: string }
interface MonitorStatusChanged { monitor_id: uuid; asset_id: uuid?; name: string; from: string; to: string; error: string }
interface AgentConnectionChanged { agent_id: uuid; asset_id: uuid; online: boolean }
interface InventoryChanged { asset_id: uuid; kind: AssetKind }
interface LiveMetrics { asset_id: uuid; ts: ts; cpu_pct: number?; mem_used: number?; mem_total: number?; disk_used: number?; disk_total: number?; net_rx_bps: number?; net_tx_bps: number?; load1: number? }
interface BandwidthTotal { ts: ts; rx_bps: number; tx_bps: number; capacity_mbps: number; usage_pct: number }
// ddos.* → DDoSEvent
interface EnergyReading { asset_id: uuid; ts: ts; watts: number }   // energy.reading, one per successful poll (§11)
```

The cadence of the periodic `bandwidth.total` pushes is the `realtime.update_ms`
setting (§2, default 5 s, 500 ms..10 s); it takes effect on the next tick after a
change. DDoS events are provider-driven, not periodic: clients should never poll
the DDoS views faster than the smallest `sync_interval_seconds` of the summary's
`providers` (or faster than `realtime.update_ms`).

## 3. Inventory

```ts
interface Location {
  id: uuid; name: string; kind: 'datacenter'|'homelab'|'office'|'cloud'|'colocation'|'other';
  provider: string; address: string; city: string; country_code: string; notes: string;
  asset_count: number; created_at: ts; updated_at: ts;
}
interface AgentBrief { id: uuid; status: 'active'|'revoked'; online: boolean; version: string; last_seen_at: ts? }
interface AssetRef { id: uuid; kind: AssetKind; name: string; status: AssetStatus }
interface Asset {
  id: uuid; kind: AssetKind; subtype: string; parent_id: uuid?; location_id: uuid?;
  name: string; hostname: string; description: string; tags: string[];
  provider: string; os: string; cpu_model: string; cpu_cores: number?; memory_bytes: number?;
  disk_bytes: number?; bandwidth_capacity_mbps: number?; hypervisor: string; image: string;
  source: Source; external_ref: string?;   // discovery reference (agent-protocol.md §5); host-local ones (containers, ZFS) are "agent:<host asset id>:<ref>"
  discovered_state: string;
  status: AssetStatus; status_reason: string; status_changed_at: ts?; maintenance: boolean;
  monitoring: boolean;       // false → neutral 'monitoring_off' status, never down/up, no alerts
  monthly_cost_cents: number?; currency: string; management_url: string;
  attributes: Record<string, string>;
  primary_ip: ip?;            // from ip_addresses with status 'assigned': IPv4 first, then is_primary, then lowest address
  agent: AgentBrief?;
  parent: AssetRef?; location: { id: uuid; name: string }?;
  children_count: number;
  live: LiveMetrics?;         // latest live sample (≤ 5 min old) or null
  created_at: ts; updated_at: ts;
}
interface AssetInterface { name: string; mac: string; addresses: string[]; mtu: number?; speed_mbps: number?; is_up: boolean; is_uplink: boolean; is_virtual: boolean; rx_bps: number; tx_bps: number; updated_at: ts }
interface AssetFilesystem { mountpoint: string; device: string; fstype: string; total_bytes: number; used_bytes: number; updated_at: ts }
interface AssetDetail extends Asset {
  ancestors: AssetRef[];               // root first
  children: Asset[];                   // direct children
  interfaces: AssetInterface[];
  filesystems: AssetFilesystem[];
}
// The asset detail page composes data owned by other modules through their own
// endpoints filtered by asset (each guarded by its own permission):
//   GET /ipam/addresses?asset_id=…        GET /monitors?asset_id=…
//   GET /storage/pools?asset_id=…         GET /storage/allocations?asset_id=…
//   GET /backups/jobs?asset_id=…          GET /metrics/assets/{id}?range=…
//   GET /bandwidth/history?asset_id=…     GET /status/events?asset_id=…
//   GET /agents?q=… (or Asset.agent)      GET /ddos/events?asset_id=…
interface TreeNode { id: uuid; kind: AssetKind; subtype: string; name: string; status: AssetStatus; children: TreeNode[] }
```
* `GET /api/v1/locations?q&limit&offset` [assets:read] → `List<Location>`
* `POST /api/v1/locations` [assets:write] `{ name; kind; provider?; address?; city?; country_code?; notes? }` → `Location`
* `GET|PATCH|DELETE /api/v1/locations/{id}` [assets:read | assets:write] (delete: assets keep `location_id=null`)
* `GET /api/v1/assets?kind&subtype&parent_id&location_id&status&tag&source&q&sort&limit&offset` [assets:read] → `List<Asset>`
  `sort` ∈ `name,-name,status,-status,created_at,-created_at,kind` (default `name`); `status` sorts by
  severity (down, degraded, unknown, maintenance, monitoring_off, up) and `kind` by hierarchy (server, vm, container),
  both then by name. `parent_id=none` → roots only; `location_id=none` → assets without location.
  `q` matches name/hostname/primary IP/tags. Unknown `sort` or malformed filters → `422`.
* `POST /api/v1/assets` [assets:write] body = editable fields:
  `{ kind; subtype?; parent_id?; location_id?; name; hostname?; description?; tags?; provider?; os?; cpu_model?; cpu_cores?; memory_bytes?; disk_bytes?; bandwidth_capacity_mbps?; hypervisor?; image?; maintenance?; monitoring?; monthly_cost_cents?; currency?; management_url?; attributes? }`
  Rules: server ⇒ no parent; vm ⇒ parent is a server, or no parent (standalone
  VM such as an external VPS, which then owns its `location_id`); container ⇒ parent is
  server|vm (required); children with a parent always inherit `location_id` from their
  root server (sending a different non-null value → `422` on `location_id`); `name` 1–128;
  `tags` ≤ 32 × 1–48 chars `[a-z0-9._:-]` (lower-cased); `attributes` ≤ 50 keys;
  `management_url` must be http(s). → `201 AssetDetail`.
* `GET /api/v1/assets/{id}` [assets:read] → `AssetDetail`
* `PATCH /api/v1/assets/{id}` [assets:write] same fields (all optional; `kind` immutable; re-parent validated, no cycles) → `AssetDetail`.
  `maintenance: true` dismisses a down whose outage is expected; `monitoring: false` disables
  monitoring altogether: the status engine pins the asset to the neutral `monitoring_off` status
  (before maintenance, which it outranks), it never transitions down/up and raises no alerts until
  monitoring is re-enabled. `monitoring` defaults to `true`.
  Discovered assets (`source ≠ 'manual'`): fields owned by discovery (`os`, `cpu_*`, `memory_bytes`,
  `disk_bytes`, `hypervisor`, `image`, and `subtype`/`parent_id` of discovered guests and containers)
  are read-only → `422` "is managed by discovery"; `hostname` may be filled while empty. A write that
  races with a concurrent hierarchy change is retried, then answers `409` ("please retry").
* `DELETE /api/v1/assets/{id}` [assets:write] → `204` (cascades children; frees assigned IPs; agent-measured
  backup targets of a deleted asset become `capacity_source: 'manual'` with `asset_id: null`, keeping their
  last measured `total_bytes`/`used_bytes`/`capacity_updated_at` and `mountpoint`)
* `GET /api/v1/assets/tree?location_id` [assets:read] → `{ locations: { location: Location; assets: TreeNode[] }[]; unassigned: TreeNode[] }`
  (`location_id=none` → only `unassigned`; an unknown location id → empty lists, not `404`).
  Trees may be deeper than server → vm → container (nested virtualisation is allowed).
* `GET /api/v1/assets/tags` [assets:read] → `{ items: { tag: string; count: number }[] }`
* `GET /api/v1/assets/{id}/smart` [assets:read] → `{ disks: SmartDisk[]; tests: SmartTest[] }` (empty lists when the
  asset has no agent with the `smart` capability; unknown asset → `404`).
  `SmartDisk = { device; model; serial; health: 'passed'|'failed'|'unknown'; temperature_c?: number|null; power_on_hours?: number|null; last_test_type?; last_test_status?; last_test_hours?: number|null; updated_at }`.
  `SmartTest = { id; device; type: 'short'|'long'; status: 'requested'|'done'|'failed'|'expired'; requested_at; result_at?; result_status?; result_hours?: number|null }` (last 50 entries, newest first).
* `POST /api/v1/assets/{id}/smart-tests` [assets:write] body `{ device: string; type: 'short'|'long' }` → `201 SmartTest`
  (status `requested`). The agent starts the self-test on its next report; the result is read from the drive's
  self-test log in later reports. `422` when `device` is empty, `type` is invalid, or a test is already pending
  on that device (audit `asset.smart_test.request`).

## 4. IPAM

```ts
interface SubnetUsage { size: string /* decimal string, IPv6 safe */; assigned: number; reserved: number; dhcp: number; deprecated: number; free: string; not_ours?: string; utilization_pct: number }
interface SubnetRange { id: uuid; first: ip; last: ip; description: string; created_at: ts }
interface Subnet {
  id: uuid; cidr: cidr; version: 4 | 6; name: string; description: string;
  location: { id: uuid; name: string }?; routed_to: AssetRef?;
  vlan_id: number?; gateway: ip?; dns_servers: ip[]; is_public: boolean; tags: string[];
  parent_subnet_id: uuid?;   // smallest strictly containing subnet
  ranges: SubnetRange[];     // owned ranges (empty when the whole usable range is ours)
  usage: SubnetUsage; created_at: ts; updated_at: ts;
}
type IPStatus = 'assigned' | 'reserved' | 'dhcp' | 'deprecated';
interface IPAddress {
  id: uuid; address: ip; version: 4 | 6; status: IPStatus;
  subnet: { id: uuid; cidr: cidr; name: string }?; asset: AssetRef?;
  interface_name: string; is_primary: boolean; dns_name: string; mac: string; description: string;
  reserved_until: ts?; source: Source; created_at: ts; updated_at: ts;
}
interface SubnetSlot { address: ip; status: IPStatus | 'free' | 'network' | 'broadcast' | 'gateway' | 'not_ours'; ip: IPAddress? }
```

**Owned ranges.** A subnet may declare up to 64 *owned ranges*: when it has at least one, only the
addresses inside them are ours to hand out. Addresses of the usable range outside every range get
the `not_ours` slot status (not actionable, excluded from `/free` and from allocation) and are
reported in `usage.not_ours` (and the summary's per-version `not_ours`) as `usable − Σ range sizes`.
`usage.free` only counts what is left **inside** the ranges. Recorded rows outside the ranges still
exist and are shown (reality over configuration); discovery (agent/proxmox) is never blocked, but
manually creating or moving an address outside the ranges of its most specific subnet → `422`
(details `{ address }`). Allocation picks the first free address across the ranges in order.
Ranges must be inside the usable range of the subnet, well-formed, same family, non-overlapping
(overlap → `409`) and ordered first ≤ last; rows are never rewritten when a range is removed.

* `GET /api/v1/ipam/summary` [ipam:read] → `{ subnets: number; addresses: number; v4: { size: string; assigned: number; reserved: number; dhcp: number; free: string; not_ours?: string; utilization_pct: number }; v6: { …same } ; public_v4_assigned: number }`
  Computed over **top-level** subnets only (nested subnets are not counted twice). `size` is the raw
  prefix size; `free` = usable − rows inside the usable range − the gateway when it is not recorded.
* `GET /api/v1/ipam/subnets?q&location_id&version&is_public&limit&offset` [ipam:read] → `List<Subnet>` (sorted by cidr)
* `POST /api/v1/ipam/subnets` [ipam:write] `{ cidr; name?; description?; location_id?; routed_to_asset_id?; vlan_id?; gateway?; dns_servers?; is_public?; tags? }` → `Subnet`
  (cidr normalised to network address; duplicate → 409; the gateway must be a **usable host
  address** of the subnet — network/broadcast and IPv6 `::` → 422; IPv4 ≥ /8, IPv6 ≥ /32)
  Usable addresses: IPv4 /31 and IPv6 /127 (RFC 6164) → both, /32 and /128 → 1, otherwise IPv4
  excludes network and broadcast and IPv6 excludes the `::` subnet-router anycast address.
  `usage` counts every address row inside the subnet (nested subnets included);
  `utilization_pct` is rounded to 2 decimals.
* `GET|PATCH|DELETE /api/v1/ipam/subnets/{id}` (cidr immutable: an unchanged `cidr` in PATCH is accepted, a different one → 422; delete cascades addresses).
  Subnet `q` also matches tags and containment (`q=10.0.0.5` finds the subnets holding it).
* `GET /api/v1/ipam/subnets/{id}/slots?offset&limit` [ipam:read] → `List<SubnetSlot>` — every address of the subnet in order (IPv4 only; IPv6 → `422 validation_failed`; `limit` default 256, ≤ 1024). `total` = subnet size.
  A slot shows the recorded row first, then network/broadcast, then gateway, then `not_ours` (outside
  every owned range), else `free`. Positions reserved
  by nested subnets (their network/broadcast for IPv4 < /31, IPv6 subnet-router anycast, gateway) are
  reported as `network`/`broadcast`/`gateway` too.
* `GET /api/v1/ipam/subnets/{id}/free?limit` [ipam:read] → `{ items: ip[] }` first free host addresses (excludes network/broadcast for IPv4 < /31, gateway; IPv6 skips `::` subnet-router anycast — for the subnet itself and for every subnet nested in it), `limit` default 10, ≤ 256. With owned ranges, only addresses inside the ranges are proposed.
* `POST /api/v1/ipam/subnets/{id}/allocate` [ipam:write] `{ status: 'assigned'|'reserved'; asset_id?; description?; dns_name?; is_primary? }` → `201 IPAddress` (next free, never an address reserved by the subnet or by a nested subnet — same rule as `/free`; with owned ranges, the walk covers the ranges in order; `409` when full; unknown fields → 422;
  concurrency-safe via `SELECT … FOR NO KEY UPDATE` on the subnet row — plain `FOR UPDATE` deadlocked against
  concurrent manual inserts; after 8 lost races → `409` "retry")
* `GET /api/v1/ipam/subnets/{id}/ranges` [ipam:read] → `{ items: SubnetRange[] }` (sorted by first address)
* `POST /api/v1/ipam/subnets/{id}/ranges` [ipam:write] `{ first: ip; last: ip; description? }` → `{ items: SubnetRange[] }` (the full list, sorted; 64 ranges per subnet → `422`; overlap → `409`; outside the usable range, wrong family or first > last → `422`)
* `DELETE /api/v1/ipam/subnets/{id}/ranges/{rid}` [ipam:write] → `204` (unknown → `404`)
* `GET /api/v1/ipam/addresses?q&status&asset_id&subnet_id&version&source&limit&offset` [ipam:read] → `List<IPAddress>` (`q` also matches the MAC)
* `POST /api/v1/ipam/addresses` [ipam:write] `{ address; status; asset_id?; interface_name?; is_primary?; dns_name?; mac?; description?; reserved_until? }` → `IPAddress`
  (subnet auto-detected = most specific containing subnet, may be null; `assigned` requires `asset_id`; duplicate → 409;
  `is_primary` without `asset_id` → 422; `reserved_until` with a status other than `reserved` → 422; an address
  outside the owned ranges of its subnet → `422` `{ address }` — only discovery records those)
* `GET|PATCH|DELETE /api/v1/ipam/addresses/{id}` (delete = release). PATCH also accepts `address`
  (the subnet link is re-detected) and `source` (only `'manual'`). Discovered rows (`source`
  `agent`/`proxmox`) can only be edited together with `source: 'manual'` in the same PATCH, which
  turns them into manual records that discovery never touches again; otherwise `422`.
  Leaving `reserved` clears `reserved_until`, removing the asset clears `is_primary`, unless the PATCH sets them.
  Deleting a discovered row is allowed, but the next agent report may record it again.

## 5. Storage & backups

```ts
type PoolType = 'local'|'dir'|'lvm'|'lvm-thin'|'zfs'|'ceph'|'nfs'|'cifs'|'iscsi'|'btrfs'|'san'|'nas'|'pbs'|'other';
interface StoragePool {
  id: uuid; asset: AssetRef?; location: { id: uuid; name: string }?;
  name: string; type: PoolType; total_bytes: number; used_bytes: number; free_bytes: number;
  allocated_bytes: number;   // sum of allocations
  usage_pct: number; overcommit_pct: number; // allocated / total * 100
  shared: boolean; content: string[]; enabled: boolean; source: Source; external_ref: string?;
  notes: string; allocation_count: number; created_at: ts; updated_at: ts;
}
interface StorageAllocation { id: uuid; pool: { id: uuid; name: string }; asset: AssetRef?; name: string; size_bytes: number; source: Source; notes: string; created_at: ts; updated_at: ts }
interface StorageSummary {
  total_bytes: number; used_bytes: number; free_bytes: number; allocated_bytes: number;
  usage_pct: number; overcommit_pct: number; pools: number;
  by_type: { type: PoolType; total_bytes: number; used_bytes: number; pools: number }[];
  backup: { total_bytes: number; used_bytes: number; free_bytes: number; usage_pct: number; targets: number };
  warnings: { pool_id: uuid; name: string; usage_pct: number }[];   // pools above alerts.storage_warn_pct
}
type BackupTargetType = 'pbs'|'storage_box'|'s3'|'nfs'|'smb'|'sftp'|'server'|'other';
interface BackupTarget {
  id: uuid; name: string; type: BackupTargetType; asset: AssetRef?; location: { id: uuid; name: string }?;
  provider: string; endpoint: string; capacity_source: 'manual'|'agent'; mountpoint: string;
  total_bytes: number; used_bytes: number; free_bytes: number; usage_pct: number; warn_threshold_pct: number;
  jobs_count: number; failed_jobs: number; capacity_updated_at: ts?; notes: string; created_at: ts; updated_at: ts;
}
type BackupStatus = 'success'|'warning'|'failed'|'running'|'unknown';
interface BackupJob {
  id: uuid; target: { id: uuid; name: string }; asset: AssetRef?; name: string; schedule: string; retention: string;
  enabled: boolean; last_run_at: ts?; last_status: BackupStatus; last_size_bytes: number?; last_message: string;
  notes: string; created_at: ts; updated_at: ts;
}
```
* `GET /api/v1/storage/summary` [storage:read] → `StorageSummary` (shared pools counted once; disabled
  pools and pools with `total_bytes = 0` count in the totals but never produce `warnings`)
* `GET /api/v1/storage/pools?asset_id&location_id&type&source&q&sort&limit&offset` [storage:read] → `List<StoragePool>`
  `sort` ∈ `name`, `usage_pct`, `total_bytes`, `created_at` (±, default `name`).
  **Effective location**: a pool (or backup target) without its own `location_id` shows its
  asset's location in `location`, and the `location_id` filter follows the same rule.
* `POST /api/v1/storage/pools` [storage:write] `{ name; type; asset_id?; location_id?; total_bytes; used_bytes?; shared?; content?; enabled?; notes? }` → `StoragePool` (`total_bytes` required)
* `GET|PATCH|DELETE /api/v1/storage/pools/{id}` (discovered pools: only `location_id`, `notes` editable → other fields 422;
  they can be deleted — their allocations go with them — and come back if still reported)
* `GET /api/v1/storage/allocations?pool_id&asset_id&limit&offset` [storage:read] → `List<StorageAllocation>`
* `POST /api/v1/storage/allocations` [storage:write] `{ pool_id; asset_id?; name?; size_bytes; notes? }` (`size_bytes` required)
* `PATCH|DELETE /api/v1/storage/allocations/{id}` (manual only)
Every `/backups/*` route answers `404 module_disabled` while `features.backups` is off (§2).

* `GET /api/v1/backups/targets?q&type&sort&limit&offset` [storage:read] → `List<BackupTarget>` (`sort` as for pools)
* `POST /api/v1/backups/targets` [storage:write] `{ name; type; asset_id?; location_id?; provider?; endpoint?; capacity_source; mountpoint?; total_bytes?; used_bytes?; warn_threshold_pct?; notes? }`
  (`capacity_source` required, no default; manual targets need `used ≤ total`; an `endpoint` URL containing a password → 422)
  `capacity_source: 'agent'` targets take `total`/`used` from the filesystem mounted at `mountpoint`
  on `asset_id`, reported by its agent: any `total_bytes`/`used_bytes` in the body → 422. Switching
  to agent mode, or changing `asset_id`/`mountpoint`, resets them to 0 and `capacity_updated_at` to
  `null` until the next report; manual edits set `capacity_updated_at` to the edit time.
* `GET|PATCH|DELETE /api/v1/backups/targets/{id}` (delete cascades to the target's jobs)
  Deleting the asset an agent-measured target reads from (directly or through a parent) turns the target
  into a manual one (`asset_id: null`, last measured capacity and `mountpoint` kept); point it at another
  asset to measure it again.
* `GET /api/v1/backups/jobs?target_id&asset_id&status&limit&offset` [storage:read] → `List<BackupJob>`
* `POST /api/v1/backups/jobs` [storage:write] `{ target_id; asset_id?; name; schedule?; retention?; enabled?; notes? }`
* `GET|PATCH|DELETE /api/v1/backups/jobs/{id}`
* `POST /api/v1/backups/jobs/{id}/report` [storage:write] `{ status: BackupStatus; size_bytes?; finished_at?: ts; message?: string }` → `BackupJob` — for backup scripts using an API token. `failed` publishes notification event `backup.failed`.
  Each report replaces every `last_*` field (no `size_bytes` → `last_size_bytes: null`); reports are applied in
  arrival order; `finished_at` more than 5 min in the future → 422; `backup.failed` fires on every failed report.

## 6. Agents & telemetry

```ts
interface Agent {
  id: uuid; asset: AssetRef; status: 'active'|'revoked'; online: boolean;
  version: string; protocol_version: number; os: string; arch: string; hostname: string;
  capabilities: string[]; report_interval_seconds: number; collect_docker: boolean; collect_proxmox: boolean;
  last_seen_at: ts?; last_ip: ip?; last_inventory_at: ts?; created_at: ts; updated_at: ts;
}
interface EnrollmentToken {
  id: uuid; name: string; token_prefix: string; asset: AssetRef?; asset_kind: 'server'|'vm';
  parent_asset: AssetRef?; location: { id: uuid; name: string }?;
  max_uses: number; use_count: number; expires_at: ts; revoked_at: ts?; created_at: ts;
  state: 'active'|'expired'|'exhausted'|'revoked';
}
interface InstallInfo {
  server_url: string; script_url: string; version: string;
  binaries: { os: string; arch: string; binary: string; sha256: string; size: number }[];
}
interface InstallCommands { command: string; premium_command: string; uninstall_command: string }
```
* `GET /api/v1/agents?status&online&q&limit&offset` [agents:read] → `List<Agent>` (q matches
  name, hostname, version, last IP or agent id)
* `GET /api/v1/agents/{id}` [agents:read] → `Agent`
* `PATCH /api/v1/agents/{id}` [agents:write] `{ report_interval_seconds? /* 5..3600 */; collect_docker?; collect_proxmox? }` → `Agent`
* `POST /api/v1/agents/{id}/revoke` [agents:write] → `Agent` (status `revoked`)
* `DELETE /api/v1/agents/{id}` [agents:write] → `204` (asset kept)
* `GET /api/v1/agents/install-info` [agents:read] → `InstallInfo`
* `GET /api/v1/agents/enrollment-tokens?include_inactive` [agents:read] → `{ items: EnrollmentToken[] }`
* `POST /api/v1/agents/enrollment-tokens` [agents:write] `{ name?; asset_id?; asset_kind?; parent_asset_id?; location_id?; max_uses? /*1..1000, default 1*/; expires_in_hours? /*1..720, default 24*/ }`
  → `201 { token: EnrollmentToken; secret: string /* ide_…, shown once */; install: InstallCommands }`
  where `command = "(echo INFRADASH_ENROLL_TOKEN=<secret>; curl -fsSL <server>/install.sh) | sudo bash -s"`
  (the secret reaches the installer on stdin, never in the argv of `sudo`/`bash`),
  `premium_command = command + " -- --premium"`, `uninstall_command = "curl -fsSL <server>/install.sh | sudo bash -s -- --uninstall"`.
  `<server>` is `instance.public_url`, else `INFRADASH_PUBLIC_URL`, else the request's scheme and host;
  only shell-safe URLs are used, and when none is available the request fails with `409`.
  With `asset_id`, `asset_kind` comes from that asset and `parent_asset_id`/`location_id` must be
  empty (422); `parent_asset_id` is only accepted with `asset_kind: 'vm'` and is optional there
  (a standalone VM — external VPS — enrolls without a host server). Empty-string ids count as absent.
* `DELETE /api/v1/agents/enrollment-tokens/{id}` [agents:write] → `204` (revoke)

### Metrics & bandwidth
```ts
interface MetricPoint { ts: ts; cpu_pct: number?; mem_used: number?; mem_total: number?; disk_used: number?; disk_total: number?; net_rx_bps: number?; net_tx_bps: number?; load1: number? }
interface MetricSeries { asset_id: uuid; range: TimeRange; step_seconds: number; points: MetricPoint[] }
interface BandwidthAsset { asset: AssetRef; parent_id: uuid?; location_id: uuid?; rx_bps: number; tx_bps: number; capacity_mbps: number?; usage_pct: number? }
interface BandwidthSummary { ts: ts; total: { rx_bps: number; tx_bps: number; capacity_mbps: number; usage_pct: number }; assets: BandwidthAsset[] }
interface BandwidthHistory {
  asset_id: uuid?; range: TimeRange; step_seconds: number;
  points: { ts: ts; rx_bps: number; tx_bps: number }[];
  stats: { rx_avg: number; tx_avg: number; rx_max: number; tx_max: number; rx_p95: number; tx_p95: number; rx_bytes: number; tx_bytes: number };
}
```
* `GET /api/v1/metrics/assets/{id}?range` [metrics:read] → `MetricSeries` (raw samples for 1h/6h, rollups beyond; ≤ 720 points via `date_bin`)
  Default `range` `1h`. Steps: 1h → 10 s, 6h → 30 s, 24h → 5 min, 7d → 15 min, 30d → 1 h (bins aligned on
  2000-01-01 UTC). `load1` is `null` on 24h/7d/30d (rollups do not store it); rollup ranges include raw
  samples newer than the last rollup.
* `GET /api/v1/metrics/live` [metrics:read] → `{ items: LiveMetrics[] }`
* `GET /api/v1/bandwidth/summary` [metrics:read] → `BandwidthSummary` (assets = servers and VMs with live data, sorted by rx+tx desc; total = servers only; `usage_pct = max(rx,tx) / capacity`)
* `GET /api/v1/bandwidth/history?asset_id&range` [metrics:read] → `BandwidthHistory` (no `asset_id` = total of servers; p95 over 5-min buckets)
  Default `range` `24h`. `*_avg` and `*_p95` are computed over 5-minute bucket averages; `*_max` is the larger
  of the bucket maximum and the highest returned point; `*_bytes` integrates each bucket average over the
  time it covers. `usage_pct` values are rounded to 2 decimals (`0` when the capacity is unknown).
  For every range the statistics cover the whole charted window (for `7d`/`30d`, the 5-minute buckets from
  the first chart bucket, about 7 / 30 days; for `1h`/`6h`/`24h`, the 5-minute buckets of the range).

## 7. Monitoring & notifications

```ts
type MonitorType = 'icmp' | 'tcp' | 'http';
type MonitorStatus = 'up' | 'down' | 'unknown' | 'paused';
interface Monitor {
  id: uuid; asset: AssetRef?; name: string; type: MonitorType; target: string; port: number?;
  interval_seconds: number; timeout_ms: number; failure_threshold: number;
  http_method: 'GET'|'HEAD'|'POST'; expected_status: string; http_keyword: string; verify_tls: boolean;
  enabled: boolean; status: MonitorStatus; consecutive_failures: number;
  last_checked_at: ts?; last_latency_ms: number?; last_error: string; status_changed_at: ts?;
  uptime_24h: number?; uptime_7d: number?;   // percent, null without data
  created_at: ts; updated_at: ts;
}
interface MonitorResult { ts: ts; ok: boolean; latency_ms: number?; error: string }
interface StatusEvent { id: number; asset: AssetRef?; monitor: { id: uuid; name: string }?; from_status: string; to_status: string; reason: string; occurred_at: ts }
interface StatusSummary {
  assets: Record<AssetStatus, number> & { total: number };
  monitors: Record<MonitorStatus, number> & { total: number };
  agents: { total: number; online: number; offline: number };
  problems: (Asset & { duration_seconds: number })[];   // assets down/degraded, longest first
}
type NotificationType = 'webhook' | 'discord' | 'slack' | 'telegram' | 'email';
type NotificationEvent = 'asset.down' | 'asset.up' | 'asset.degraded' | 'monitor.down' | 'monitor.up'
  | 'agent.offline' | 'agent.online' | 'ddos.started' | 'ddos.ended' | 'storage.threshold' | 'backup.failed';
interface NotificationChannel {
  id: uuid; name: string; type: NotificationType; config: Record<string, unknown>;
  secret_fields_set: string[];  // names of secret fields that have a value (values never returned)
  events: NotificationEvent[]; enabled: boolean; last_sent_at: ts?; last_error: string; created_at: ts; updated_at: ts;
}
```
* `GET /api/v1/monitors?asset_id&status&type&q&limit&offset` [monitoring:read] → `List<Monitor>`
* `POST /api/v1/monitors` [monitoring:write] `{ asset_id?; name; type; target; port?; interval_seconds?; timeout_ms?; failure_threshold?; http_method?; expected_status?; http_keyword?; verify_tls?; enabled? }` → `Monitor`
  (tcp requires port; http target must be http(s) URL; icmp/tcp target = hostname or IP; link-local/cloud-metadata targets rejected)
  Limits and defaults: `name` ≤ 128; `interval_seconds` 10..86400 (default 30); `timeout_ms` 100..60000
  (default 5000) and ≤ `interval_seconds × 1000` so checks never overlap; `failure_threshold` 1..20
  (default 3); `http_method` default `GET`; `expected_status` (default `"200-399"`) ≤ 128 characters and
  ≤ 32 codes/ranges; `http_keyword` ≤ 256 and not allowed with `HEAD` (422). A `port` sent for icmp or
  http is dropped (stored as `null`). Hostnames must be ASCII (punycode for IDNs). Loopback and private
  targets are allowed on purpose (internal monitoring).
* `GET|PATCH|DELETE /api/v1/monitors/{id}`. Toggling `enabled` records a status transition
  (→ `paused`, and `paused` → `unknown` on resume) in `status_events` and publishes `monitor.status_changed`.
  Deleting a monitor deletes its results and status history.
* `GET /api/v1/monitors/{id}/results?range` [monitoring:read] → `{ points: MonitorResult[] /* ≤ 720, downsampled: ok=all ok in bucket */; uptime_pct: number?; avg_latency_ms: number? }`
* `POST /api/v1/monitors/{id}/check` [monitoring:write] → `MonitorResult` (runs now, rate limited 1/5 s per monitor → `429`;
  on a disabled monitor the result is recorded but the monitor stays `paused` and no failure is counted)
* `GET /api/v1/status/summary` [monitoring:read] → `StatusSummary` (`problems` capped at 500, longest first;
  agents count only active agents)
* `GET /api/v1/status/events?asset_id&monitor_id&from&to&limit&offset` [monitoring:read] → `List<StatusEvent>`
  A monitor transition carries the monitor's asset as `asset`, and `asset_id` also returns the transitions
  of that asset's monitors (one history per asset). Asset `reason`s are human-readable ("agent offline",
  "2/3 monitors down", "maintenance mode").
* `GET /api/v1/notifications/channels` [monitoring:read] → `{ items: NotificationChannel[] }`
* `POST /api/v1/notifications/channels` [monitoring:write] `{ name; type; config?; secrets?: Record<string,string>; events: NotificationEvent[]; enabled? }`
  Per type — `webhook`: secrets `{ url; signing_secret? /* 16..512 chars */ }`; `discord`: secrets `{ webhook_url }`;
  `slack`: secrets `{ webhook_url }`; `telegram`: config `{ chat_id }`, secrets `{ bot_token }`;
  `email`: config `{ host; port? /* default 587 */; username?; from; to /* comma-separated */ }`, secrets `{ password? }`.
  Unknown config/secret keys and invalid formats (Discord/Slack host and path, bot token, `chat_id`,
  link-local or metadata webhook URLs and SMTP hosts) → 422 with details such as `config.chat_id` or `secrets.url`
  (secret values are never echoed). `events` is required on create and may be empty (the channel never fires).
  A Telegram `chat_id` sent as a number is stored and returned as a string.
  **Email delivery**: SMTP with STARTTLS (mandatory when offered, refused in clear text otherwise; default
  port 587) or implicit TLS on 465; AUTH PLAIN only when a password is set (username defaults to the local
  part of `from`); plain-text body, UTF-8, subject RFC 2047-encoded; 15 s timeout, same retry policy as HTTP.
  **Webhook delivery**: `POST` JSON `{ event: string; data: object; at: ts; instance: { name: string; url: string? } }`
  with headers `X-InfraDash-Event: <event>` and, when `signing_secret` is set,
  `X-InfraDash-Signature: sha256=<hex hmac_sha256(signing_secret, body)>`. Besides the `NotificationEvent`s,
  `event` can be `test` (test endpoint) or `summary` (a burst grouped into one message:
  `data = { count: number; counts: Record<string, number>; items: { event; data; at }[] /* ≤ 100 */; truncated: boolean }`).
  Outbound requests ignore `HTTP(S)_PROXY` (destination checks must see the real address), time out after
  10 s per attempt and are retried with backoff (`Retry-After` honoured).
* `GET|PATCH|DELETE /api/v1/notifications/channels/{id}` (PATCH `secrets`: provided keys replaced, missing keys kept, `""` clears).
  PATCH may change `type`: the channel then starts from an empty config and secrets, so the new type's
  required fields must be sent in the same PATCH (else 422).
* `POST /api/v1/notifications/channels/{id}/test` [monitoring:write] → `{ ok: boolean; message: string }`
  (a failed delivery is still `200` with `ok: false`; 10 calls/min per channel → `429`)

## 8. Integrations & anti-DDoS

```ts
interface IntegrationField {
  key: string; label: string; type: 'string'|'url'|'number'|'boolean'|'select'|'password'|'string_list'|'textarea';
  required: boolean; secret: boolean;
  // exception to the null rule: the four keys below are omitted when not applicable
  default?: unknown; options?: { value: string; label: string }[];
  help?: string; placeholder?: string;
}
interface IntegrationType { type: string; category: 'hypervisor'|'ddos'; name: string; description: string; fields: IntegrationField[]; supports_sync: boolean; supports_webhook: boolean }
interface Integration {
  id: uuid; type: string; name: string; config: Record<string, unknown>; secret_fields_set: string[];
  enabled: boolean; sync_interval_seconds: number; status: 'pending'|'ok'|'error'|'disabled';
  last_sync_at: ts?; last_error: string; webhook_url: string?;   // for inbound webhook types
  created_at: ts; updated_at: ts;
}
interface DDoSEvent {
  id: uuid; integration: { id: uuid; name: string; type: string }; external_id: string; ip: ip; asset: AssetRef?;
  status: 'active'|'ended'; vector: string; peak_bps: number?; peak_pps: number?;
  started_at: ts; ended_at: ts?; duration_seconds: number; details: Record<string, unknown>;
}
interface ProtectedIP { integration: { id: uuid; name: string }; ip: string; asset: AssetRef?; mitigation: 'auto'|'permanent'|'off'|'unknown'; under_attack: boolean; updated_at: ts }
interface DDoSSummary {
  active_attacks: number; attacks_24h: number; attacks_30d: number; protected_ips: number; ips_under_attack: number;
  max_peak_bps_30d: number?; last_attack: DDoSEvent?;
  providers: { id: uuid; name: string; type: string; status: string; last_sync_at: ts?; sync_interval_seconds: int }[];
  timeline: { day: string /* YYYY-MM-DD */; attacks: number; peak_bps: number? }[];   // last 30 days
}
```
* `GET /api/v1/integrations/types` [integrations:read] → `{ items: IntegrationType[] }`
  Built-in types: `proxmox` (fields: `base_url` url, `token_id` string, `token_secret` password/secret,
  `verify_tls` boolean default true, `tls_fingerprint_sha256` string, `node_asset_map`? no — nodes are matched/created
  automatically), `ddos_ovh` (`endpoint` select ovh-eu|ovh-ca|ovh-us, `application_key`, `application_secret` secret,
  `consumer_key` secret, `ip_blocks` string_list), `ddos_generic_http` (`url`, `headers` textarea secret
  "Name: value" lines, `items_path`, field mappings `id_field`, `ip_field`, `status_field`, `active_value`,
  `started_field`, `ended_field`, `vector_field`, `bps_field`, `pps_field`, rate units `bps_unit`,
  `pps_unit` (`bps`, `kbps`, `mbps` or `gbps`; the value of the mapped rate field is stored multiplied
  to raw units — set `gbps` when the provider reports `gbps_attack`), `ddos_webhook` (`signing_secret` secret;
  `webhook_url` shown after creation).
* `GET /api/v1/integrations` [integrations:read] → `{ items: Integration[] }`
* `POST /api/v1/integrations` [integrations:write] `{ type; name; config; secrets?: Record<string,string>; enabled?; sync_interval_seconds? /* 15..86400, default 60 */ }` → `Integration` (validated against the type's fields)
  In `config`, an empty value (`""`, empty list) counts as absent (the field default applies); number and
  boolean fields also accept numeric and `"true"`/`"false"` strings; a `string_list` also accepts one
  comma- or newline-separated string. Errors use `config.<key>` / `secrets.<key>` detail keys.
  Proxmox: `verify_tls: false` is refused (422) unless `tls_fingerprint_sha256` is set.
  Anti-DDoS types are also checked on create and PATCH (422 on the named key): `ddos_webhook`
  `signing_secret` ≥ 16 characters; `ddos_generic_http` `url` must be an absolute http(s) URL without
  credentials (`user:pass@`; use `headers`), `headers` at most 32 `Name: value` lines of ≤ 8 KiB with valid
  characters and none of the transport headers (`Host`, `Content-Length`, `Transfer-Encoding`,
  `Connection`, `Upgrade`, `TE`, `Trailer`, `Keep-Alive`, `Proxy-Authorization`, `Proxy-Connection`,
  `Expect`) — messages cite line numbers, never values —, every `*_path`/`*_field` a valid dot path
  (`data.attacks`, `items[0].ip`), `*_unit` one of `bps`, `kbps`, `mbps`, `gbps`, and `id_field`/`ip_field`
  must identify an attack; `ddos_ovh`
  `ip_blocks` at most 64 valid IP addresses or CIDR blocks.
* `GET|PATCH|DELETE /api/v1/integrations/{id}` (PATCH `config` **replaces** the whole object, so send it
  complete; `secrets` merge as for notifications). `webhook_url` (inbound types) is
  `<public base URL>/api/hooks/<category>/<id>`, or the path alone when no safe base URL is known.
  Changing a configuration field that decides where the credentials are sent — any `url` field (Proxmox
  `base_url`, generic HTTP `url`) — requires every stored secret to be sent again in the same request
  (`secrets.<key>`: a new value, or `""` to clear it); otherwise → `422 validation_failed` with
  `details` `{"secrets.<key>": "must be provided again when config.<field> changes"}` for each stored
  secret, and nothing is changed (when the stored secrets cannot be decrypted, every secret field of the
  type is reported). Other fields (name, enabled, sync interval, token ID, TLS options, mappings…) can be
  changed without resending secrets. A holder of `integrations:write` thus cannot point an integration at
  their own host to capture its write-only credentials on the next test or sync.
* `POST /api/v1/integrations/{id}/test` [integrations:write] → `{ ok: boolean; message: string; details: Record<string, unknown>? }`
  (`details` is always present, `null` when empty). Expected failures (network, credentials) are `200` with
  `ok: false`. For non-syncing types (`ddos_webhook`) an enabled integration's `status` follows the test result;
  testing a disabled integration is allowed and leaves it `disabled`.
* `POST /api/v1/integrations/{id}/sync` [integrations:write] → `{ ok: boolean; message: string }`
  Waits for the sync (joining one already running), up to the shorter of the interval and 5 minutes.
  `409` when the type does not sync, the integration is disabled, or its type is not available on this server.
  For syncing types `status`/`last_error` reflect the last sync and `last_sync_at` is the last **successful** sync.
* `POST /api/hooks/ddos/{integration_id}` public, header `X-InfraDash-Signature: sha256=<hex hmac(signing_secret, body)>`,
  `X-InfraDash-Timestamp: <unix seconds>` (±300 s; HMAC is over `timestamp + "." + body`), body
  `{ events: { id: string; ip: string; status: 'active'|'ended'; vector?: string; peak_bps?: number; peak_pps?: number; started_at?: ts; ended_at?: ts }[] }` → `202 { accepted: number }`
  At most 500 events and 256 KiB; 60 requests/min per client IP (behind a proxy this needs
  `INFRADASH_TRUSTED_PROXIES`); `415` for a non-JSON `Content-Type`; unknown fields → 422; `404` when the
  integration does not exist, is disabled or is not a `ddos_webhook`; `401` on a bad or stale signature
  (audited, without secrets). Webhook-reported ended attacks are final: a late `active` only merges peaks.
  Each accepted delivery sets the (enabled) integration's `status` to `ok`, clears `last_error` and sets
  `last_sync_at` to the delivery time (`updated_at` unchanged: it versions the configuration), so a webhook
  integration does not stay `pending` until someone runs a test.
* While `features.ddos` is off (§2), `/ddos/*` and the webhook answer `404 module_disabled` and the `ddos`
  integration types disappear from the integration routes (`not_found` on their integrations).
* `GET /api/v1/ddos/summary` [ddos:read] → `DDoSSummary`
  `protected_ips` = distinct IPs over all integrations; `ips_under_attack` = distinct IPs with an active event;
  `attacks_24h`, `attacks_30d`, `max_peak_bps_30d` use rolling windows on `started_at`; `timeline` covers
  30 UTC days including today.
* `GET /api/v1/ddos/events?status&ip&asset_id&integration_id&from&to&limit&offset` [ddos:read] → `List<DDoSEvent>`
  `from`/`to` return attacks **overlapping** the window (still active or `ended_at ≥ from`, and
  `started_at ≤ to`); `ip` accepts an address or a CIDR block (containment).
* `GET /api/v1/ddos/events/{id}` [ddos:read] → `DDoSEvent`
* `GET /api/v1/ddos/ips?integration_id&under_attack&limit&offset` [ddos:read] → `List<ProtectedIP>`
  Webhook and generic HTTP integrations have no list of protected IPs: the IPs they report under attack
  are recorded with mitigation `unknown` and are not removed automatically. OVH replaces its list on
  each complete sync.

OVHcloud notes: attacks are mitigation entries with `auto=true` that are not `removalPending`; manual
entries count as `permanent` mitigation; the per-attack statistics endpoint is no longer in the live API,
so OVH events usually have `peak_bps`/`peak_pps` = `null`; IPv6 attacks are not reported by OVH.

## 9. Views: topology, overview, search

```ts
type TopoNodeType = 'internet' | 'location' | 'server' | 'vm' | 'container' | 'backup_target' | 'storage_pool';
// TopoNode.data and TopoEdge.data are sparse property bags: keys that do not apply are
// OMITTED (not null) — an explicit exception to the null rule, for graphs of up to 10 000 nodes.
interface TopoNode {
  id: string;                 // "<type>:<uuid>", "internet"
  type: TopoNodeType; ref_id: uuid?; label: string; sublabel: string; status: AssetStatus?;
  parent: string?;            // id of grouping/containment parent (location for servers, server for vms...)
  data: { subtype?: string; primary_ip?: ip; rx_bps?: number; tx_bps?: number; cpu_pct?: number; mem_pct?: number;
          capacity_mbps?: number; usage_pct?: number; children_count?: number; agent_online?: boolean; tags?: string[] };
}
interface TopoEdge { id: string; source: string; target: string; type: 'contains'|'hosts'|'uplink'|'backup'|'storage'; data: { rx_bps?: number; tx_bps?: number } }
interface TopologyGraph { nodes: TopoNode[]; edges: TopoEdge[]; generated_at: ts }
interface TopologyLayout { id: uuid; name: string; is_default: boolean; positions: Record<string, { x: number; y: number }>; viewport: { x: number; y: number; zoom: number }; options: Record<string, unknown>; updated_at: ts; created_at: ts }
interface Overview {
  generated_at: ts; instance_name: string;
  assets: { total: number; by_kind: Record<AssetKind, number>; by_status: Record<AssetStatus, number> };
  problems: { id: uuid; kind: AssetKind; name: string; status: AssetStatus; status_reason: string; status_changed_at: ts?; parent_name: string?; location_name: string? }[];
  agents: { total: number; online: number; offline: number };
  monitors: { total: number; up: number; down: number };
  bandwidth: { rx_bps: number; tx_bps: number; capacity_mbps: number; usage_pct: number; top: { asset: AssetRef; rx_bps: number; tx_bps: number }[] };
  ipam: { v4_size: string; v4_used: number; v4_free: string; utilization_pct: number; subnets: number };
  storage: { total_bytes: number; used_bytes: number; allocated_bytes: number; usage_pct: number };
  backup: { total_bytes: number; used_bytes: number; usage_pct: number; targets: number; failed_jobs: number };
  ddos: { active: number; last_24h: number; active_events: DDoSEvent[] };
  recent_events: StatusEvent[];   // last 10
}
interface SearchResult { type: 'asset'|'location'|'subnet'|'ip'|'backup_target'|'monitor'; id: uuid; label: string; sublabel: string; status: string?; url: string /* SPA path */ }
```
* `GET /api/v1/topology/graph?include=containers,backups,storage&location_id` [topology:read] → `TopologyGraph`
  (`internet` node → uplink edges to servers with `rx_bps/tx_bps`; `location` → `contains` → server → `hosts` → vm → `hosts` → container; backup jobs → `backup` edges asset → target; pools → `storage` edges)
  Pools hosted by a server hang from it (`parent` = server, one `storage` edge server → pool). Host-less
  pools (`asset_id: null`: shared Ceph/NFS storages, SAN/NAS) follow the backup-target rules: grouped under
  their location (`parent` = location node, else none), one `storage` edge from each consuming asset kept in
  the graph (assets with an allocation on the pool), and, with `location_id`, kept only when in that
  location or used by a kept asset.
* `GET /api/v1/topology/layouts` [topology:read] → `{ items: TopologyLayout[] }`
* `POST /api/v1/topology/layouts` [topology:write] `{ name; is_default?; positions; viewport; options? }` → `TopologyLayout`
* `GET|PUT|DELETE /api/v1/topology/layouts/{id}` [topology:read | topology:write] (PUT = full replace; positions ≤ 10 000 entries;
  layout bodies up to 2 MiB). Once a layout exists exactly one is the default: the first layout becomes the
  default whatever `is_default` says; un-setting or deleting the default promotes the most recently updated
  other layout (a single layout stays the default). Responses show the resulting state.
* `GET /api/v1/overview` [overview:read] → `Overview`
  `agents` counts active agents only. `ipam` covers top-level subnets: `v4_size` is the **usable** size of
  top-level IPv4 subnets (`v4_used + v4_free = v4_size`), while `v4_free` and `utilization_pct` equal
  `/ipam/summary` `v4.free` / `v4.utilization_pct` (whose `v4.size` is the raw prefix size); `subnets` counts
  all subnets. `bandwidth.top` ranks servers and VMs by rx+tx. `ddos.active_events` is capped at 50, newest
  first. `backup.failed_jobs` counts jobs whose last status is `failed`, disabled ones included.
* `GET /api/v1/search?q&limit` [authenticated; results filtered by the caller's read permissions] → `{ items: SearchResult[] }` (q ≥ 2 chars, limit default 10, ≤ 25).
  Locations and backup targets link to `/locations` and `/backups` (no detail page). IP addresses are only
  searched when `q` looks like the start of an address.

## 10. Web routes (SPA paths used in links)

| Path | Page |
|---|---|
| `/` | Dashboard |
| `/tv` | TV / kiosk view (fullscreen; accepts `#token=idt_…`) |
| `/login`, `/login/2fa`, `/setup` | Auth flow |
| `/topology` | Topology graph |
| `/servers`, `/vms`, `/containers` | Asset lists (by kind) |
| `/assets/:id` | Asset detail (any kind) |
| `/locations` | Locations |
| `/ipam`, `/ipam/subnets/:id` | IPAM overview, subnet detail (grid) |
| `/bandwidth` | Bandwidth |
| `/ddos` | Anti-DDoS |
| `/storage`, `/storage/pools/:id` | Storage |
| `/backups` | Backup targets & jobs |
| `/energy`, `/energy/pdus`, `/energy/tariffs` | Energy & costs (overview, PDUs, tariffs) |
| `/monitoring`, `/monitoring/:id`, `/monitoring/events` | Monitors, monitor detail, status history |
| `/agents` | Agents & enrollment |
| `/integrations` | Integrations |
| `/notifications` | Notification channels |
| `/admin/users`, `/admin/roles`, `/admin/tokens`, `/admin/audit` | Access management |
| `/settings` | Instance settings |
| `/profile` | Own profile, password, 2FA, sessions, personal tokens |

## 11. Energy & costs

Optional module (`features.energy`, off by default, §2): every route below answers
`404 module_disabled` while it is off. Only **servers** have power sources (VMs and containers
draw from their host). The server polls the sources itself — credentials never leave it — and
integrates the readings into hourly energy; costs are never stored but computed from the hourly
energy and the tariff in effect at each hour, so a corrected or back-dated tariff re-prices history.
Months and days are **UTC**.

```ts
type EnergySourceType = 'redfish' | 'ipmi' | 'pdu' | 'manual';
type EnergySourceStatus = 'pending' | 'ok' | 'error' | 'disabled';
// config per type — every key is present in responses (defaults applied)
interface RedfishConfig { url: string /* https://host[:port] */; username: string; verify_tls: boolean /* default true */;
  tls_fingerprint_sha256: string /* "" or AA:BB:… */; chassis_id: string /* "" = first chassis reporting power */ }
interface IpmiConfig { host: string; port: number /* default 623 */; username: string /* ≤ 16 bytes */;
  cipher_suite: 0 | 3 | 17 /* 0 = automatic: 17, else 3 */; privilege: 'user' | 'operator' | 'administrator' /* default user */ }
interface ManualConfig { watts: number /* constant draw, 0 < watts ≤ 100000 */ }
// 'pdu' sources have an empty config: their outlets are listed in `outlets`
interface EnergySource {
  asset: AssetRef; type: EnergySourceType; enabled: boolean; poll_interval_seconds: number;
  config: RedfishConfig | IpmiConfig | ManualConfig | Record<string, never>;
  secret_fields_set: string[];                       // 'password' for redfish/ipmi
  outlets: { pdu: { id: uuid; name: string }; outlet: number }[];   // pdu sources only, else []
  status: EnergySourceStatus; last_error: string; last_reading_at: ts?; last_watts: number?;
  created_at: ts; updated_at: ts;
}
type PduProfile = 'apc' | 'raritan' | 'eaton' | 'custom';
interface EnergyPDU {
  id: uuid; name: string; location: { id: uuid; name: string }?; host: string; port: number;
  snmp_version: 'v2c' | 'v3'; v3_username: string; v3_auth_protocol: '' | 'sha' | 'sha256'; v3_priv_protocol: '' | 'aes';
  profile: PduProfile; oid_template: string /* custom only, else "" */; multiplier: number;
  secret_fields_set: string[];                       // community | auth_password, priv_password
  outlets: { outlet: number; asset: AssetRef }[];    // mapped outlets, by outlet number
  notes: string; created_at: ts; updated_at: ts;
}
interface EnergyTariff {
  id: uuid; location: { id: uuid; name: string }?;   // null = default tariff (servers without a location tariff)
  currency: string /* ISO 4217, e.g. EUR */; price_per_kwh: number;
  effective_from: string /* YYYY-MM-DD, UTC */; effective_to: string? /* next tariff's start, exclusive */;
  current: boolean; notes: string; created_at: ts; updated_at: ts;
}
interface EnergyTestResult { ok: boolean; message: string; watts: number? }
interface Money { currency: string; amount: number }
interface EnergyServer {
  asset: AssetRef; location: { id: uuid; name: string }?;
  source: { type: EnergySourceType; enabled: boolean; status: EnergySourceStatus; last_error: string;
            last_reading_at: ts?; poll_interval_seconds: number }?;   // null: no source (past consumption only)
  watts: number?;                 // live draw (last reading, if recent)
  avg_watts_24h: number?;
  month_to_date_kwh: number; forecast_kwh: number; last_month_kwh: number;
  coverage_pct: number?;          // share of the tracked part of the month that has readings
  tariff: { id: uuid; currency: string; price_per_kwh: number; location: { id: uuid; name: string }? }?;  // in effect today
  cost_per_hour: Money?;
  month_to_date_cost: Money[]; forecast_cost: Money[]; last_month_cost: Money[];
}
interface EnergySummary {
  generated_at: ts;
  month: { start: ts; end: ts /* exclusive */; elapsed_pct: number };
  live: { watts: number; servers_reporting: number; servers_configured: number; errors: number };
  energy: { month_to_date_kwh: number; forecast_kwh: number; last_month_kwh: number;
            uncosted_month_to_date_kwh: number };   // consumed while no tariff applied
  costs: { currency: string; cost_per_hour: number; month_to_date: number; forecast: number; last_month: number }[];
  servers: EnergyServer[];        // highest live draw first, then servers without live reading, by name
}
interface EnergyHistory { asset_id: uuid; range: '1h'|'6h'|'24h'|'7d'|'30d'; step_seconds: number; points: { ts: ts; watts: number }[] }
interface EnergyDaily { month: string /* YYYY-MM */; asset_id: uuid?; days: { day: string; kwh: number; costs: Money[] }[];
  total_kwh: number; costs: Money[] }
```

Rounding: watts 1 decimal, kWh 3, money 4, percentages 2. Every list of `Money` is sorted by
currency and holds one entry per currency that applied (a location whose tariff changes currency
mid-month shows both).

**Sources**
* `GET /api/v1/energy/servers/{id}` [energy:read] → `EnergySource` (`404` when the server has none)
* `PUT /api/v1/energy/servers/{id}` [energy:write] `{ type; enabled?: boolean /* default true */;
  poll_interval_seconds?: number /* 10..3600, default 60 */; config?: object; secrets?: Record<string,string>;
  outlets?: { pdu_id: uuid; outlet: number }[] }` → `EnergySource` (full replace: creates or updates)
  * The asset must be a server (`422` on `asset_id` otherwise).
  * `config` is validated strictly per type (unknown keys → `422` `config`). Redfish: `url` must be
    `https://host[:port]` without credentials, path or query; `verify_tls: false` needs
    `tls_fingerprint_sha256`. IPMI: `privilege` above `user` only for BMCs that refuse DCMI power readings
    to plain users.
  * `secrets`: `password` (redfish ≤ 256 bytes, ipmi ≤ 20 bytes), required. While the type is
    unchanged they merge with the stored ones (provided keys replaced, `""` clears, missing kept); a new
    type starts from none. Changing where the credentials are sent (redfish `url`, ipmi `host`/`port`)
    requires sending every stored secret again, as for integrations (§8).
  * `outlets` (`pdu` sources only, 1–8, numbers 1..4096, e.g. both feeds of a dual-PSU server): an outlet
    belongs to one server at a time (`409`); an unknown PDU → `422`.
  * Saving resets `status` to `pending` until the next poll. Audit `energy.source.create` / `.update`
    (`metadata.secret_fields_changed`, never values).
* `DELETE /api/v1/energy/servers/{id}` [energy:write] → `204` (measured energy is kept for the reports)
* `POST /api/v1/energy/servers/{id}/test` [energy:write] → `EnergyTestResult` — reads the saved source
  once (also when disabled) without storing the reading. Failures are `200` with `ok: false`.
  Shares a budget of 10 tests/min per user with the PDU test (`429` + `Retry-After`).
* `GET /api/v1/energy/servers/{id}/history?range=1h|6h|24h|7d|30d` (default `24h`) [energy:read] →
  `EnergyHistory` — average power per step (1h → 60 s, 6h → 5 min, 24h → 15 min from raw readings;
  7d → 1 h, 30d → 3 h from hourly energy). Steps without readings are absent (gaps).

Polling: every source is read at its interval (16 at a time, at most 25 s per reading); each successful
reading publishes `energy.reading` on topic `energy`. Energy between two readings is the trapezoid
of their power, split over UTC hours; a gap above `3 × interval + 30 s` is not bridged (the server
was unreachable or off). Raw readings follow `metrics.raw_retention_hours`; hourly energy follows
`energy.hourly_retention_days`. Outbound connections refuse link-local, multicast, unspecified,
broadcast and cloud-metadata addresses; private and loopback addresses are allowed.

**PDUs** (SNMP; one request per PDU and poll whatever the number of mapped outlets)
* `GET /api/v1/energy/pdus` [energy:read] → `{ items: EnergyPDU[] }` (by name)
* `POST /api/v1/energy/pdus` [energy:write] `{ name; location_id?; host; port? /* 161 */; snmp_version;
  v3_username?; v3_auth_protocol?; v3_priv_protocol?; profile; oid_template?; multiplier? /* 1 */; notes?;
  secrets?: { community? } | { auth_password?; priv_password? } }` → `EnergyPDU`
  * v2c requires `community`; v3 requires `v3_username` (≤ 32), passwords of 8–256 characters for the
    protocols set (`priv` requires `auth`), and refuses a password whose protocol is not set.
  * Profiles read the outlet's active power in watts: `apc` (PowerNet `rPDU2OutletMeteredStatusActivePower`),
    `raritan` (PDU2 `measurementsOutletSensorValue`, active power), `eaton` (`outletWatts`). `custom` takes an
    `oid_template` containing `{outlet}` (e.g. `1.3.6.1.4.1.x.y.{outlet}`). The value read is multiplied by
    `multiplier` (e.g. `0.1` for a PDU reporting tenths of watts). Check the mapping with the test route.
* `GET|PATCH|DELETE /api/v1/energy/pdus/{id}` (PATCH: every field optional; `secrets` merge as for sources;
  switching `snmp_version` drops the stored secrets; changing `host`/`port` requires sending them again).
  Delete → `409` while an outlet is mapped to a server.
* `POST /api/v1/energy/pdus/{id}/test` [energy:write] `{ outlet: number }` → `EnergyTestResult`

**Tariffs** (price per kWh per location, with history)
* `GET /api/v1/energy/tariffs?location_id` (`none` = default tariffs only) [energy:read] → `{ items: EnergyTariff[] }`
  (default tariffs first, then by location name, newest `effective_from` first)
* `POST /api/v1/energy/tariffs` [energy:write] `{ location_id?: uuid /* null = default */; currency; price_per_kwh /* 0..1000, ≤ 6 decimals */;
  effective_from: string /* YYYY-MM-DD ≥ 2000-01-01 */; notes? }` → `EnergyTariff`
  (`409` when the location already has a tariff starting that day)
* `PATCH /api/v1/energy/tariffs/{id}` [energy:write] `{ currency?; price_per_kwh?; effective_from?; notes? }` → `EnergyTariff`
  (`location_id` is fixed at creation: `422`)
* `DELETE /api/v1/energy/tariffs/{id}` [energy:write] → `204`

The tariff of an hour is the location's tariff in effect at that hour (latest `effective_from` ≤ hour),
else the default tariff in effect, else none: the energy counts in `uncosted_month_to_date_kwh` and in
no currency. A server's location is the one it has when the hour is recorded.

**Reports**
* `GET /api/v1/energy/summary` [energy:read] → `EnergySummary`
  * `live.servers_configured` counts enabled sources, `errors` those in `error`, `servers_reporting` those
    with a live reading. `servers` lists every server with a source or with energy this month or last month.
  * **Forecast** for the month = energy measured so far + average power × the tracked seconds left without
    readings (the rest of the month and the gaps since tracking started — the earlier of the source's
    creation and its first reading of the month). Average power: last 7 days of readings (at least 15 min),
    else the live reading. The projected part is priced at today's tariff. Disabled sources are not
    projected. `coverage_pct` = covered / tracked seconds so far.
* `GET /api/v1/energy/daily?month=YYYY-MM&asset_id` (default: current month; all servers) [energy:read] →
  `EnergyDaily` (every day of the month listed, `kwh: 0` and `costs: []` without data)

Audit actions: `energy.source.create|update|delete|test`, `energy.pdu.create|update|delete|test`,
`energy.tariff.create|update|delete`. Permissions: `energy:read` (granted to the `operator` and `viewer`
system roles), `energy:write`.
