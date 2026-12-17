# InfraDash — Architecture

InfraDash is a self-hosted web platform to visualise and manage infrastructure, from a
homelab to a hosting provider: dedicated servers, VMs (VPS/VDS/LXC), containers, IP
addresses, storage, backups, bandwidth, status monitoring, topology graph, anti-DDoS
monitoring, and access management.

This document is the **source of truth** for structure, conventions and ownership.
The REST contract lives in [`api.md`](api.md), the agent wire protocol in
[`agent-protocol.md`](agent-protocol.md), the database schema in
`internal/server/db/migrations/*.sql`.

---

## 1. Components

```
                ┌──────────────────────────── InfraDash server (Go, single binary) ───┐
 Browser ──────▶│  SPA (React, embedded)   /api/v1 (REST, cookie session or bearer)   │
 (dashboard,    │  WebSocket /api/v1/realtime/ws (ticket auth)                         │
  TV kiosk)     │  Background workers: status engine, monitor scheduler, metric       │
                │  rollups/retention, Proxmox sync, anti-DDoS polling, notifications  │
                └───────────────┬───────────────────────────────▲─────────────────────┘
                                │ PostgreSQL                    │ HTTPS push (outbound only)
                                ▼                               │ /api/agent/v1/*
                         ┌────────────┐               ┌─────────┴──────────┐
                         │ PostgreSQL │               │ infradash-agent    │ on servers / VMs
                         └────────────┘               │ (Go, static binary)│ docker, proxmox
                                                      └────────────────────┘ collectors
```

| Binary | Path | Purpose |
|---|---|---|
| `infradash-server` | `cmd/infradash-server` | API + SPA + workers |
| `infradash-agent` | `cmd/infradash-agent` | Metrics/inventory collector, pushes to server |
| `infradash-installer` | `cmd/infradash-installer` | Premium animated TUI installer for the agent |
| `install.sh` | `deploy/install.sh` (served by server at `/install.sh`) | Ultra-simple one-liner installer |

Agents **never listen on a port**: they only make outbound HTTPS requests. The server
can therefore manage hosts behind NAT/firewalls and the attack surface on monitored
hosts is zero.

### Proxmox strategy (hybrid)

* **Agent mode (recommended)**: the agent installed on a Proxmox node auto-detects
  Proxmox (`/etc/pve` + `pveversion`) and queries the **local** API
  (`https://127.0.0.1:8006`) with a dedicated **read-only API token** (`PVEAuditor` role,
  user `infradash@pve`). The installer creates this token automatically with `pveum`.
  TLS is pinned to the node's own certificate fingerprint. The Proxmox API never has to
  be exposed to the dashboard network.
* **Agentless mode**: an *integration* of type `proxmox` lets the server poll a Proxmox
  API remotely (token + TLS fingerprint pinning) for users who don't want agents.
* Both use the same client package `pkg/proxmox` and the same external reference
  format (see `agent-protocol.md` §5), so using both never creates duplicates.
* Agents can additionally be installed **inside** VMs for in-guest metrics (filesystems,
  Docker containers). The server auto-links the in-guest agent with the VM discovered
  through Proxmox (MAC address match, then hostname), and an agent enrolled with a server
  token on a node created by the agentless integration is linked to that node
  (agent-protocol.md §2).
* Guest IPs come from the QEMU guest agent. On Proxmox VE 8 this needs `VM.Monitor`, which
  `PVEAuditor` lacks (VMs are then listed without IPs); Proxmox VE 9's
  `VM.GuestAgent.Audit` is part of `PVEAuditor` (agent-protocol.md §6).

---

## 2. Repository layout

```
cmd/
  infradash-server/main.go
  infradash-agent/main.go
  infradash-installer/main.go
pkg/                         # importable by server AND agent
  protocol/                  # agent <-> server wire types (versioned)
  proxmox/                   # Proxmox VE API client + discovery helpers
  redfish/                   # Redfish power reading client (BMC over HTTPS)
  ipmi/                      # IPMI v2.0 / RMCP+ client (DCMI power reading)
  snmp/                      # SNMP v2c / v3 (USM) Get client
internal/
  server/
    config/                  # env-based configuration
    db/                      # pgx pool, goose migrations (embedded)
      migrations/*.sql
    httpx/                   # JSON/error/pagination/validation helpers
    identity/                # Principal, permission catalog, authz middlewares
    apitypes/                # JSON types shared by modules (AssetRef, OKMessage…)
    livecache/               # in-memory latest metrics per asset (TTL 5 min)
    discovery/               # inventory reconciliation shared by telemetry and the
                             #   Proxmox integration (agent-protocol.md §6)
    integrationsapi/         # integration type registry contract (TypeDef, Runner)
    publicurl/               # resolves the public base URL (shell-safe)
    events/                  # in-process event bus
    secrets/                 # AES-256-GCM encryption of stored secrets
    ratelimit/               # keyed token-bucket limiter
    audit/                   # audit logger (+ HTTP module)
    auth/                    # sessions, passwords, TOTP, API tokens, login endpoints
    middleware/              # security headers, logging, recovery, real IP, body limits
    realtime/                # WebSocket hub + tickets
    settings/                # typed settings store (+ HTTP module)
    features/                # optional module switches (features.* settings, Gate middleware)
    core/                    # Module interface + Deps container
    app/                     # wiring: builds deps, mounts modules, runs workers
    webui/                   # embedded SPA (web/dist) + SPA fallback handler
    modules/
      system/                # /healthz, /readyz, /api/v1/version
      auditlog/              # GET /audit
      settingsapi/           # GET/PATCH /settings
      users/                 # users, roles, API tokens, sessions mgmt
      inventory/             # locations + assets (servers, vms, containers), tags, tree
      ipam/                  # subnets, addresses, free listing, allocation
      storage/               # storage pools, allocations, backup targets/jobs
      telemetry/             # agents, enrollment, agent API, ingestion, metrics,
                             #   bandwidth, downloads + install.sh serving
      monitoring/            # monitors, checkers, status engine, status events
      notifications/         # notification channels, dispatcher (webhook, Discord,
                             #   Slack, Telegram)
      ddos/                  # anti-DDoS providers (OVH, generic HTTP, webhook), events,
                             #   protected IPs, POST /api/hooks/ddos/{id}
      integrations/          # integration registry + scheduler, Proxmox sync
      views/                 # topology graph + layouts, overview (dashboard/TV), search
      energy/                # power sources (Redfish, IPMI, PDU SNMP, manual), poller, hourly
                             #   energy, tariffs per location, costs and monthly forecast
  agent/                     # agent internals (config, collectors, transport, runner)
  installer/                 # installer internals (steps engine + TUI)
web/                         # React + TypeScript + Vite SPA
deploy/                      # install.sh, systemd unit, docker-compose, Caddy/Nginx examples
Dockerfile                   # multi-stage image build (web → Go → distroless)
.github/                     # CI, CodeQL, release workflows, Dependabot, issue templates
scripts/e2e/                 # end-to-end scenarios against a running server
docs/
```

**Optional modules.** Niche features can be switched off by an administrator with the public
`features.*` settings (`internal/server/features`): `backups` (storage module's backup routes),
`ddos` (ddos module + `ddos` integration types) and `energy`. A switched-off module keeps its
data, answers `404 module_disabled` through `features.Gate`, and its workers idle; the SPA hides
its pages and widgets. Add a module switch by declaring a `features.<name>` bool setting and
gating its routes — never by deleting data.

Modules are registered in `internal/server/app/modules.go`, one line each. Order matters
in one case: a module exposing integration types (`TypeDefs()`, e.g. `ddos`) must be
registered **before** `integrations`, which receives the collected types (a provider
registered after it is refused at start-up).

### Module anatomy (server)

Every module under `internal/server/modules/<name>/` follows the same split, one concern
per file, so changes stay local:

| File | Content |
|---|---|
| `module.go` | `New(deps *core.Deps) (*Module, error)`, `Name()`, `RegisterRoutes`, optional `RegisterPublicRoutes`, optional `Start(ctx)` |
| `model.go` (or `model_<entity>.go`) | API/domain structs with JSON tags |
| `repository.go` (or `repo_<entity>.go`) | SQL only (pgx), no HTTP |
| `service.go` (or `service_<entity>.go`) | Business rules + validation, emits events, writes audit |
| `handler.go` (or `handler_<entity>.go`) | HTTP decode → service → encode |
| `routes.go` | Route table + permission requirements |
| `*_test.go` | Unit tests (pure logic) and DB tests (skipped without `INFRADASH_TEST_DATABASE_URL`) |

Modules may **read** any table (dashboards need joins). A module **writes** only the
tables it owns (see §6), except the documented ingestion paths. Cross-module *reactions*
go through the event bus (`internal/server/events`), never through direct calls into
another module's internals.

---

## 3. Conventions

### Go
* Go 1.27, standard library first. `log/slog` for logging (JSON in production).
* Router: `chi/v5`. DB: `pgx/v5` (`pgxpool`), hand-written SQL with **positional
  parameters only** — never string-concatenate user input into SQL. Dynamic `ORDER BY`
  must go through an allow-list map.
* Migrations: `goose` v3, embedded, run at startup.
* IDs: UUID v4 strings (`github.com/google/uuid`). Validate every path UUID with
  `httpx.PathUUID`.
* Errors: return `*httpx.Error` from services for client errors; anything else is a 500
  whose detail is logged but **never** sent to the client.
* Context everywhere; every outbound call has a timeout.
* No `panic` in request paths. No global mutable state except registered singletons in
  `app`.
* Do **not** run `go mod tidy` in parallel work; dependencies are pre-declared in
  `go.mod`.

### HTTP API
* Base path `/api/v1`, JSON, `snake_case` fields, RFC 3339 UTC timestamps.
* Bytes as integers (bytes). Rates in **bits per second** (`*_bps`). Capacities entered
  by humans in **Mbps** (`*_mbps`).
* Lists: `{"items": [...], "total": n, "limit": l, "offset": o}`; query `limit` (default
  50, max 500), `offset`, `q`, `sort`.
* Errors: `{"error": {"code": "...", "message": "...", "details": {"field": "msg"}}}`.
* Request bodies limited to 1 MiB (agent reports: 4 MiB decompressed), unknown JSON
  fields rejected.

### Web
* React 19 + TypeScript (strict) + Vite + Tailwind CSS v4.
* Data: TanStack Query; routing: React Router; graph: `@xyflow/react` + `elkjs`;
  charts: Recharts; i18n: `react-i18next` (**en** + **fr**, every string translated);
  validation: `zod`; icons: `lucide-react`; motion: `motion`.
* No external CDN at runtime (fonts are self-hosted via `@fontsource`), so the strict CSP
  works and the app runs air-gapped.
* Feature folders: `web/src/features/<feature>/` own their pages, components, query
  hooks and i18n namespace (`web/src/i18n/locales/{en,fr}/<feature>.json`).
* Shared API types live in `web/src/api/types/*.ts` and mirror `docs/api.md` exactly.
* Build output: `web/dist`, hashed files under **`static/`** (Vite `build.assetsDir`, not the
  default `assets/`, because `/assets/:id` is an SPA route). `make web` copies it into
  `internal/server/webui/dist`, embedded in the server binary. The server caches `/static/*`
  forever (immutable), revalidates everything else (`index.html`: `no-cache`), answers 404
  for anything missing under `/static/` or with a file extension, and falls back to
  `index.html` for client routes. Without a UI build, a placeholder page explains how to
  build it, so the server always compiles.

---

## 4. Security model

| Area | Measure |
|---|---|
| Passwords | argon2id (m=64 MiB, t=3, p=2, 16-byte salt), min length 12, max 256 |
| Sessions | 32-byte random token in `infradash_session` cookie (`HttpOnly`, `Secure` unless `INFRADASH_INSECURE_COOKIES=true`, `SameSite=Lax`, `Path=/`); only SHA-256 stored; idle + absolute expiry; rotation on login and after 2FA |
| CSRF | Synchronizer token: `GET /auth/me` returns `csrf_token` bound to the session; required in `X-CSRF-Token` for unsafe methods on cookie-authenticated requests; plus `Origin` check |
| 2FA | TOTP (RFC 6238) with encrypted secret, 10 single-use recovery codes (SHA-256 hashed); can be made mandatory |
| Brute force | Per-IP rate limit on login/enroll/setup + per-account progressive lockout |
| API tokens | `idt_` + 40 random base62 chars; SHA-256 stored; scoped permissions (subset of owner's); expiry; revocation; `kiosk` tokens limited to `overview:read` |
| Agent tokens | Enrollment tokens `ide_…` (single/limited use, short expiry) exchanged for a per-agent secret `ida_…`; SHA-256 stored; revocable |
| Authorization | RBAC: roles = permission sets; every route declares its permission; ownership checks on personal resources |
| First run | `/setup` requires a one-time setup token printed in server logs (or `INFRADASH_SETUP_TOKEN`) so nobody can claim a fresh public instance |
| Secrets at rest | Integration/notification/energy (BMC, SNMP) secrets and TOTP secrets encrypted with AES-256-GCM using `INFRADASH_SECRET_KEY` (32 bytes, base64); never returned by the API |
| Transport | HSTS when TLS; agent refuses plain HTTP unless explicitly allowed; optional TLS fingerprint pinning (agent ↔ server, server ↔ Proxmox) |
| Headers | Strict CSP (`script-src 'self'`), `X-Content-Type-Options`, `Referrer-Policy: no-referrer`, `frame-ancestors 'none'`, `Permissions-Policy` |
| Outbound requests | Timeouts, response size limits, cloud-metadata addresses blocked for HTTP monitors/webhooks |
| Audit | Every mutation, login (success/failure), token creation and agent enrollment recorded in `audit_logs` |
| Agent host | Runs as unprivileged `infradash-agent` user under a hardened systemd unit; Docker access is opt-in (docker group ≈ root, user is warned) |
| Agent reports | Untrusted input: an agent only writes its own asset and children — host-local references namespaced with its asset id, Proxmox guests/storages accepted only within the node identity its server asset is bound to, addresses of other attended assets never taken over ([agent-protocol.md §6](agent-protocol.md#6-inventory-reconciliation-server)) |
| WebSocket | One-time 30 s tickets obtained via authenticated POST; `Origin` validated; events filtered by permissions |
| Session-only actions | Credential changes (`/auth/password`, 2FA, own profile, sessions) and token creation reject API tokens (`identity.RequireSession`, 403) |
| Escalation guard | `users:write` holders cannot assign roles, create/edit roles or manage users with permissions they lack themselves (403) |
| CSRF scope | The CSRF check covers the public API routes too (login, setup, logout): a request carrying a valid session cookie must send that session's token |
| Container | Distroless static image, non-root (65532), read-only root fs, no effective capability (ICMP through unprivileged sockets), `no-new-privileges` |

Threat model, accepted risks and hardening checklist: [`security.md`](security.md).

---

## 5. Status model

An asset's `status` ∈ `up | down | degraded | unknown | maintenance` is computed by the
**status engine** (monitoring module, every 5 s) from its *signals*:

* **agent signal** (if an active agent is attached): `up` when
  `last_seen_at > now - 3 × report_interval - 5s`, else `down`.
* **monitor signals**: each enabled monitor attached to the asset (`up`/`down`;
  `unknown` and `paused` ignored).
* **discovery signal** (discovered guests/containers without agent or monitor): `up`
  when `discovered_state` is `running`, `down` when `stopped`/`exited`/`missing`,
  otherwise ignored. A guest only becomes `missing` after a 3-minute absence grace period
  (live migrations between nodes reporting in either order do not flap).

Rules: `maintenance=true` → `maintenance`; no signal → `unknown`; all signals up →
`up`; all down → `down`; mixed → `degraded`. Changes write `status_events`, update
`assets.status*`, publish `asset.status_changed` on the bus (→ WebSocket + notifications).
Monitor transitions (including `paused`/`unknown` when a monitor is disabled or resumed)
are written to `status_events` too and published as `monitor.status_changed`; only
`down`/`up` transitions notify. Agents get a start-up grace period after a server restart.

---

## 6. Table ownership

| Module | Writes |
|---|---|
| auth / users | `users`, `roles`, `sessions`, `api_tokens` |
| audit | `audit_logs` |
| settings | `settings` |
| inventory | `locations`, `assets` (manual CRUD) |
| ipam | `ip_subnets`, `ip_addresses` (manual) |
| storage | `storage_pools`, `storage_allocations`, `backup_targets`, `backup_jobs` (manual) |
| telemetry | `agents`, `agent_enrollment_tokens`, `metric_samples`, `metric_rollups`; **updates** `asset_interfaces` rates only (the rows are defined by discovery); **ingestion** through `discovery` |
| discovery (package, used by telemetry and integrations) | `asset_interfaces`, `asset_filesystems`; upserts discovered `assets` (incl. `absent_since`), `storage_pools`, `storage_allocations`, `ip_addresses` (source=`agent`/`proxmox`, under the shared IPAM link lock `db.IPAMLinkLockNS`), updates `backup_targets.used/total` when `capacity_source=agent` (agent-protocol.md §6) |
| monitoring | `monitors`, `monitor_results`, `status_events`, `assets.status*` |
| notifications | `notification_channels` |
| integrations | `integrations` (status, `last_sync_at`, `last_error` included); **Proxmox sync** through `discovery` |
| ddos | `ddos_events`, `ddos_protected_ips`; inbound `POST /api/hooks/ddos/{id}` |
| views | `topology_layouts` |
| energy | `energy_sources`, `energy_source_outlets`, `energy_pdus`, `energy_samples`, `energy_hourly`, `energy_tariffs` |

Discovered rows (`source <> 'manual'`): sync overwrites runtime fields (state, sizes,
usage) but never user fields (`description`, `tags`, `location_id`, `notes`,
`attributes`, `bandwidth_capacity_mbps`, `maintenance`, `management_url`, costs).

---

## 7. Realtime

`POST /api/v1/realtime/ticket` → one-time ticket → `GET /api/v1/realtime/ws?ticket=…`.
Client messages: `{"type":"subscribe","topics":[...]}`, `{"type":"unsubscribe",...}`,
`{"type":"ping"}`. Server messages:
`{"type":"event","topic":"status","event":"asset.status_changed","data":{...},"at":"..."}`
and `{"type":"pong"}`.

| Topic | Events | Required permission (any of) |
|---|---|---|
| `status` | `asset.status_changed`, `monitor.status_changed`, `agent.connection_changed` | `assets:read`, `overview:read` |
| `inventory` | `asset.created`, `asset.updated`, `asset.deleted` | `assets:read` |
| `metrics` | `metrics.live` (per report), `bandwidth.total` (every 5 s) | `metrics:read`, `overview:read` |
| `ddos` | `ddos.event_started`, `ddos.event_updated`, `ddos.event_ended` | `ddos:read`, `overview:read` |
| `energy` | `energy.reading` (per successful poll of a power source) | `energy:read` |

The hub subscribes to the event bus and fans events out to WebSocket clients
(bounded per-client buffers; slow clients are dropped, never block publishers).
Limits: 1000 connections per server, 20 per user, 30 tickets/min per user, client messages
≤ 4 KiB and ≤ 16 topics, about 5 messages/s; connections are recycled after 55–65 min so
revocations and permission changes apply (details in api.md §2).

---

## 8. Configuration (environment)

| Variable | Default | Meaning |
|---|---|---|
| `INFRADASH_DATABASE_URL` | — (required) | PostgreSQL DSN |
| `INFRADASH_SECRET_KEY` | — (required) | base64 32-byte key for secret encryption |
| `INFRADASH_LISTEN` | `:8080` | HTTP listen address |
| `INFRADASH_PUBLIC_URL` | `` | External URL (used in agent install commands, Origin check) |
| `INFRADASH_TLS_CERT` / `INFRADASH_TLS_KEY` | `` | Optional built-in TLS |
| `INFRADASH_TRUSTED_PROXIES` | `` | Comma-separated CIDRs allowed to set `X-Forwarded-For` |
| `INFRADASH_INSECURE_COOKIES` | `false` | Allow non-`Secure` cookies (plain-HTTP LAN/dev only) |
| `INFRADASH_SETUP_TOKEN` | random, logged | First-run setup token |
| `INFRADASH_DIST_DIR` | `/opt/infradash/dist` | Agent/installer binaries served to hosts |
| `INFRADASH_LOG_LEVEL` | `info` | `debug`/`info`/`warn`/`error` |
| `INFRADASH_LOG_FORMAT` | `json` | `json`/`text` |
| `INFRADASH_DEV` | `false` | Dev mode (CORS for Vite dev server, text logs) |

Every variable also accepts `<NAME>_FILE`, the path of a file holding the value (Docker or
Kubernetes secrets). Invalid configuration lists every problem and exits with code 2.
`INFRADASH_PUBLIC_URL` can be overridden at runtime by the `instance.public_url` setting.
The trusted-proxy list accepts plain IPs as well as CIDRs.

---

## 9. Build, packaging and deployment

| Artefact | Built by | Notes |
|---|---|---|
| `bin/*` | `make build` | host platform, `-trimpath`, version via `-ldflags -X main.version` |
| `dist/linux-<arch>-infradash-{agent,installer}` + `checksums.txt` | `make dist` | static (`CGO_ENABLED=0`), amd64 + arm64, names from `protocol.ArtifactName`; served from `INFRADASH_DIST_DIR` |
| Release binaries | `make release` / `.github/workflows/release.yml` | `dist` + `linux-<arch>-infradash-server` with the embedded UI |
| Container image | `Dockerfile` (`make docker`) | stages: web (pnpm, frozen lockfile) → Go (server for `TARGETOS/TARGETARCH`, agents for both arches) → `distroless/static:nonroot`; `HEALTHCHECK` via `--healthcheck` |
| Compose stack | `deploy/docker-compose.yml` | PostgreSQL 17 (private) + InfraDash (read-only root fs, capabilities dropped, `ping_group_range` for ICMP) |

Deployment guide: [`deployment.md`](deployment.md); development workflow:
[`development.md`](development.md); troubleshooting: [`troubleshooting.md`](troubleshooting.md).
