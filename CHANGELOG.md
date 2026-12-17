# Changelog

All notable changes to InfraDash are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). Until 1.0 per major line,
minor versions may contain breaking changes; they are called out under **Changed** with
upgrade notes.

InfraDash 3.x is a complete rewrite. Versions 1.x and 2.x were a Next.js/Express
application; 3.0.0 replaces them with a single Go server, Go agents and a React SPA.

## [3.8.0] - 2026-12-18

### Added

- **Energy consumption and costs (servers).** A new optional module
  (Settings → Modules, `features.energy`, off by default). Each server can
  get a power source: its BMC over **Redfish** (HTTPS, certificate pinning
  supported) or **IPMI** (RMCP+ DCMI power reading), one or more outlets of a
  rack **PDU** read over SNMP v2c/v3 (APC, Raritan and Eaton profiles, or a
  custom OID), or a fixed **manual** wattage. The server polls them itself —
  credentials stay encrypted on the server — and integrates the readings
  into hourly energy. Electricity prices are set per location (with a
  default tariff and a history of price changes) in any currency. The new
  Energy page shows the live draw and cost per hour, the month to date, a
  forecast for the month, last month and a daily chart; each server's detail
  page gets an Energy tab with its source, a test button and a power chart.
  Migration 00017; new permissions `energy:read` (granted to the operator
  and viewer roles) and `energy:write`; new realtime topic `energy`.

### Fixed

- Assets created through the API without the `monitoring` field were
  created with monitoring off; the field now defaults to `true` as
  documented (the web form always sent it).
- Charts now draw a dot for a lone value between two gaps (a sample right
  after an outage, the first reading of a new source), which was invisible.

## [3.7.0] - 2026-12-17

### Added

- **Optional modules.** Backups and anti-DDoS can now be switched on or off
  for the whole instance in Settings → Modules (`features.backups`,
  `features.ddos`). A module that is off disappears from the navigation, the
  command palette, the dashboard, the TV view, the asset tabs, the search and
  the topology; its API answers `404 module_disabled`, anti-DDoS integration
  types are hidden and no longer synced, and backup targets raise no capacity
  alerts. Nothing is deleted: switching a module back on restores its data
  and configuration. Both modules stay on after the upgrade.

### Fixed

- The fleet strip at the top of the sidebar no longer counts assets whose
  monitoring is off: its health verdict and bar cover monitored assets only,
  and the tooltip says how many are not monitored.

## [3.6.0] - 2026-12-17

### Added

- **Per-asset monitoring toggle.** Every asset (server, VM, container) can now
  have its monitoring disabled from the asset detail page ("More actions" →
  "Disable monitoring") or from the edit form. A monitored-off asset stays
  fully inventoried and its agent keeps reporting metrics, but the status
  engine pins it to a new neutral `monitoring_off` status: it never shows as
  down or up, it leaves the problems list and it raises no alerts
  (migration 00016, new `assets.monitoring` column, default `true`). The
  dashboard, TV mode and fleet strip treat it like maintenance: present, but
  never read as an incident. Re-enabling monitoring lets the engine recompute
  the real status immediately.

- **Deleted discovered assets stay deleted.** Deleting a container or a VM/LXC
  guest from the inventory UI (or a discovered storage pool from the storage
  UI) records a tombstone (`deleted_discovered_assets`, migration 00015): the
  next inventory reports no longer re-create it — previously, the agent (or
  the Proxmox integration) brought the deleted entity back within one
  inventory interval. Siblings keep being reconciled, container references
  stay namespaced per host (a tombstone on one host never hides the same
  Docker id on another), and server assets are never tombstoned: deleting a
  server still lets its agent re-enroll or the integration re-create the
  node. See `docs/agent-protocol.md` §6.

## [3.5.0] - 2026-12-16

### Added

- **SMART disk health and self-tests** (agent capability `smart`): an agent
  where `smartctl` is available now reports the health of its physical disks
  (model, serial, passed/failed, temperature, power-on hours, newest
  self-test log entry) with every report. The snapshot is cached on the
  agent (refreshed at most every 5 minutes) and is deliberately not part of
  the inventory hash, so changing temperatures do not trigger inventory
  resends.
  - The asset detail page ("Storage" tab) gains a "SMART disks" section:
    one row per device with a health badge, temperature and power-on hours,
    plus the history of the requested self-tests. "Short test" and "Long
    test" buttons (with confirmation) queue a `smartctl -t` self-test: the
    agent starts it on its next report and the result shows up once the
    drive logs it; requests never answered expire after 24 h.
  - API: `GET /api/v1/assets/{id}/smart` [assets:read] and
    `POST /api/v1/assets/{id}/smart-tests` [assets:write]
    (audit `asset.smart_test.request`).
  - Protocol: `Report.disks` (live-only, not inventoried) and
    `ReportResponse.smart_tests` (delivered once, mark-on-delivery — a
    response lost in transit loses its tests). See `agent-protocol.md` §3.
  - New `smart` capability badge (next to Docker, Proxmox VE, PBS, ZFS) on
    the agents page and in the wizard.
  - Migration: new `asset_disks` and `asset_smart_tests` tables.

## [3.4.4] - 2026-12-16

### Added

- **Standalone VMs (external VPS)**: a VM no longer requires a host server.
  A machine hosted at an external provider is created without a parent and
  owns its location directly, instead of being forced under an inventorial
  server it does not run on.
  - API: `POST/PATCH /api/v1/assets` accept a VM with `parent_id` empty
    (with its own `location_id`); a VM with a parent keeps the inherited
    location rules, and clearing the parent of a hosted VM turns it into a
    standalone one. Containers still require a host (a Docker container
    always runs on something InfraDash knows).
  - Enrollment tokens of kind `vm` accept `parent_asset_id` optionally: a
    standalone VM enrols without a host server. The agent wizard's "new VM"
    target no longer blocks on the host picker, and its summary says
    "standalone VM" when no host is picked.
  - The asset form shows the location picker for a VM as soon as no host is
    selected, and the host picker of a VM is optional and clearable.
  - Migration: `assets_child_has_parent` now requires a parent only for
    containers.

## [3.4.3] - 2026-12-16

### Added

- **Proxmox Backup Server detection**: an agent running on a machine where
  PBS is installed (`/etc/proxmox-backup` present) now advertises a `pbs`
  capability, displayed as a "Proxmox Backup Server" badge next to the
  other detected capabilities (Docker, Proxmox VE, ZFS) on the agent and
  in the agent sheet. Detection is passive — no PBS collector, no API
  calls; it rides along in the enrollment facts and every live report,
  like the other capabilities.

## [3.4.2] - 2026-12-16

### Changed

- The agent-install wizard opens on the **premium installer** by default
  (progress, service management, auto-detection — the recommended install).
  The quick bash one-liner stays one switch away, and the uninstall tab is
  unchanged. The server already returns both commands, so this only changes
  which tab the wizard shows first.

## [3.4.1] - 2026-12-16

### Fixed

- "IPv4 in use" and the dashboard capacity no longer count the addresses
  outside the owned ranges of a subnet as used: both the IPAM overview tiles
  and the dashboard/TV `overview` endpoint now count a subnet that owns
  ranges against its ranges (like the IPAM summary already did), so the
  "not ours" space is neither usable nor used. Discovery rows recorded
  outside the ranges no longer inflate the in-use count.

## [3.4.0] - 2026-12-16

### Added

- **Manual override of "not ours" addresses** (IPAM): a free `not_ours` slot is
  now actionable from the subnet grid ("Assign anyway"). Recording the address
  — or moving an address to another `not_ours` slot — requires an explicit
  confirmation dialog, and the write is audited (`override_owned` in the audit
  metadata). This covers blocks where you only own isolated addresses that
  cannot be expressed as owned ranges.
  - API: `POST /api/v1/ipam/addresses` and `PATCH /api/v1/ipam/addresses/{id}`
    accept `override_owned: true`; without it the 422 guard applies as before.
  - The guard only gates a change of address: a row that already lives outside
    the owned ranges (discovery, or an override at creation) stays editable in
    place without the flag, including converting a discovered row to manual.
  - The details panel of a `not_ours` slot now has a description instead of
    the raw i18n key.

## [3.3.1] - 2026-12-16

### Fixed

- The "Live traffic" panel of the bandwidth page no longer hardcodes its
  "updated every 5 seconds" description: it now reflects the configured
  `realtime.update_ms` setting ("every second", "every 3 seconds", "every
  500 ms", …), in English and French.

### Notes

- `realtime.update_ms` sets how often the server pushes live values to open
  dashboards. Per-machine live metrics (`metrics.live`) can only change as
  often as the agents report, though: an agent reporting every 5 s limits the
  effective cadence of its own values to 5 s, whatever the setting. The fleet
  bandwidth total (`bandwidth.total`) is computed server-side and follows the
  setting exactly.

## [3.3.0] - 2026-12-16

### Added

- **IPAM owned ranges** (plages attribuées): a subnet can now declare up to 64 owned
  ranges (`ip_subnet_ranges` table, migration 00012). When a subnet owns ranges, only
  the addresses inside them are ours to hand out; the rest of the block becomes
  `not_ours`:
  - New endpoints: `GET/POST /api/v1/ipam/subnets/{id}/ranges` [ipam:read/write] and
    `DELETE /api/v1/ipam/subnets/{id}/ranges/{rid}` [ipam:write]. Ranges must be inside
    the usable range of the subnet, same family, first ≤ last, non-overlapping (409) and
    at most 64 per subnet; each carries an optional description.
  - `Subnet.ranges` is embedded in every subnet response (list and detail).
  - Usage is range-aware: `usage.free` counts only what is left inside the ranges, and a
    new `usage.not_ours` field (decimal string, present when ranges exist) reports the
    addresses of the usable range outside every range. The IPAM summary exposes the same
    `not_ours` per family.
  - The address grid gets a `not_ours` slot status (hatched, non-actionable) and a legend
    entry; the free listing and allocation only walk the owned ranges, in order.
  - Guard: manually creating or moving an address outside the owned ranges of its most
    specific subnet is rejected with 422 — only discovery (agent/proxmox) records rows
    there, and existing rows are never rewritten (reality over configuration).
  - UI: new "Owned ranges" section on the subnet page (list with size and description,
    add form, delete with confirmation), a "Not ours" row in the usage breakdown, and
    translations (en/fr).
- Audit actions `ipam.range.create` and `ipam.range.delete`.

## [3.2.1] - 2026-12-16

### Fixed

- Agent search by id: the `q` filter of `GET /api/v1/agents` now also matches
  the agent's UUID, so the "Open in agent" deep link of an asset page (which
  opens the agents list searched by agent id) finds the agent instead of an
  empty list.

## [3.2.0] - 2026-12-16

### Added

- Configurable realtime cadence: the new `realtime.update_ms` setting
  (500 ms..10 s, default 5 s, public) sets how often the server pushes live
  values (`bandwidth.total`, `metrics.live`) to open dashboards. It is edited
  in Settings → Realtime with a stepped slider (500 ms, 1, 2, 3, 5, 10 s) and
  takes effect on the next tick, without a restart. The frontend bandwidth and
  metrics views read the cadence from `GET /api/v1/settings/public` and adapt
  their charts automatically.

- Anti-DDoS polling respects the providers' own pace: the provider summaries
  now carry `sync_interval_seconds`, and the DDoS views never refetch faster
  than the smallest provider sync interval (or the realtime cadence, whichever
  is larger) — a fast user cadence can no longer hammer the provider API
  beyond its rate limit.

- In-app updates: a one-click "Install {version}" flow in Settings → About
  that pulls the new release and rolls the server without touching a
  terminal. A dedicated sidecar (`deploy/updater`, disabled by default) is the
  only component with access to the Docker socket: it pins the requested
  release in `deploy/.env`, pulls the image and recreates the service. The
  server proxies it through `GET /api/v1/updates/status`,
  `POST /api/v1/updates/apply` and `GET /api/v1/updates/jobs/{id}`
  [settings:write]; the dialog streams the sidecar log live, then waits for
  the restarted server to report the new version. The sidecar only accepts
  images under the configured prefix with a strict semver tag, and every
  update is audited (`server.update`). Enable it with `INFRADASH_UPDATER_URL`,
  `INFRADASH_UPDATER_TOKEN` and the `updater` compose profile — see
  deployment.md §9. The release workflow now publishes
  `ghcr.io/m4xyll/infradash-updater` alongside the application image.

## [3.1.0] - 2026-12-16

### Added

- Uptime heatmap: the monitor page shows a 90-day availability grid (one cell
  per UTC day, colour = uptime, tooltip = checks / downtime), backed by the new
  `GET /api/v1/monitors/{id}/uptime?days` endpoint (dense gap-free series plus
  the overall uptime of the window, clamped to the results retention).

- Prometheus endpoint: `GET /api/v1/metrics` [metrics:read] exposes build info,
  asset/monitor/agent status gauges and per-monitor up/latency/consecutive
  failures, for scraping by an external Prometheus (the built-in metrics page
  is unchanged).

- Email (SMTP) notification channel: notifications can now be delivered by
  email alongside Discord, Slack, Telegram, generic webhooks and PagerDuty.
  Implicit TLS on port 465, STARTTLS required elsewhere, optional AUTH PLAIN,
  RFC 2047 encoded headers, per-delivery retry of transient (4xx) SMTP errors.
  Migration `00010_email_channel` extends the `type` check to `email`.

- Scheduled maintenance windows: recurring weekly periods during which an asset
  is *expected* down. The engine reports the asset as `maintenance` (no alert,
  no notification) instead of `down` while a window is active, including windows
  that wrap past midnight. Managed on the asset's Monitoring tab (name, days,
  UTC start time, duration, enable/disable) through the new
  `/api/v1/maintenance-windows` endpoints [monitoring:read/write]; up to 100
  windows per asset. Migration `00011_maintenance_windows`.

- Agent self-update: `GET /api/agent/v1/update` (agent bearer token) returns
  the agent build the server distributes for a platform (version, download URL,
  SHA-256, size). The agent compares it with its running version and, when
  `update.enabled` is set in its configuration, checks every
  `check_interval_seconds` (default 6 h) after a successful report, downloads
  the binary, verifies its checksum and atomically replaces its executable;
  the service manager then restarts it into the new build (systemd
  `Restart=always` already does). A new `infradash-agent update [--check]`
  command runs the same flow by hand. The agents page shows an "update
  available" badge on agents running an older build than the server.

- Asset audit diff: `asset.update` audit entries now carry `metadata.changes`,
  a per-field `{from, to}` record of every modified field (long values
  truncated at 512 bytes, maps JSON-encoded, references kept as UUIDs) in
  addition to the existing `metadata.fields` name list.

- Dismiss an expected outage: each row of the dashboard problems panel has a
  "put in maintenance" action (assets:write) for a down whose outage is
  expected (planned works, known flap). The asset switches to the maintenance
  status, leaves the problems list and the status summary, and no notification
  is sent for the transition; the engine keeps recomputing its real status, so
  ending maintenance from the asset page brings the problem back if the asset
  is still down.

- Update check: the web UI compares the running server version (`GET /api/v1/version`)
  with the latest stable GitHub release and shows a dismissible badge in the top bar,
  plus a "Version" section in Settings with the installed version, the latest release,
  the time of the last check and a manual "check now". The check runs in the browser
  (read-only calls to api.github.com, allowed by the CSP, cached for 6 h in
  localStorage), so it also works on installs whose server cannot reach GitHub
  directly (e.g. IPv4-only hosts). Applying an update stays a manual operator action.

## [3.0.1] - 2026-12-15

### Fixed

- Generic HTTP anti-DDoS providers reporting attacked hosts as single-host prefixes
  (e.g. HolyCloud's `163.5.59.229/32`) no longer have every attack silently skipped:
  `ip_field` accepts `/32` and `/128` prefixes; wider prefixes are still rejected.

### Added

- Generic HTTP anti-DDoS: rate units `bps_unit` and `pps_unit` (`bps`, `kbps`, `mbps`,
  `gbps`) scale the mapped rate to raw units, so providers reporting peaks in Gbps or
  Mbps (HolyCloud) display correctly.

## [3.0.0] - 2026-12-15

The third major version: a ground-up rewrite of InfraDash in Go, with an agent-based
collection model. One static Go binary serves the REST API, the embedded web UI and the
background workers, backed by PostgreSQL. Monitored hosts run an outbound-only agent that
never opens a port. The entire feature set of V1/V2 is re-implemented and extended:
inventory, IPAM, storage and backups, live telemetry, status monitoring, notifications,
topology, anti-DDoS and access management.

This release includes the fixes from the pre-release security and correctness review
(RF-01 to RF-13). Migrations `00001_core` through `00009_backup_target_asset_delete` run
automatically at start-up.

### Added

- **Server** (`infradash-server`): single Go binary serving the REST API (`/api/v1`), the
  embedded React SPA, a WebSocket realtime channel (`/api/v1/realtime/ws`, ticket auth)
  and the background workers (status engine, monitor scheduler, metric rollups and
  retention, Proxmox sync, anti-DDoS polling, notifications). PostgreSQL with automatic
  migrations; configuration through `INFRADASH_*` environment variables (with `_FILE`
  variants); `/healthz`, `/readyz` and a `--healthcheck` flag.
- **Inventory**: locations, dedicated servers, VMs (VPS/VDS/LXC) and containers in one
  hierarchy, tags, specs, costs, custom attributes, tree view; discovered assets keep
  user-owned fields (notes, tags, locations).
- **IPAM**: IPv4 and IPv6 subnets (nested, VLANs, gateways, DNS), addresses with status
  (assigned, reserved, DHCP, deprecated), visual grid per subnet, free-address listing,
  concurrency-safe "next free IP" allocation, agent-discovered addresses, reserved ranges
  skipped during allocation.
- **Storage and backups**: storage pools (ZFS, LVM, Ceph, NFS, PBS…) with usage and
  over-commit, allocations per VM, backup targets (PBS, Storage Box, S3, NFS…) with
  agent-measured capacity, backup jobs with a report endpoint for scripts, threshold
  alerts.
- **Telemetry**: agent enrollment, live metrics, history from 1 hour to 30 days with
  rollups and retention, per-server and total bandwidth with average, maximum, 95th
  percentile (5-minute buckets) and transferred volume.
- **Monitoring**: ICMP, TCP and HTTP(S) monitors (status codes, keyword, TLS check) by IP
  or hostname, agent heartbeats and hypervisor state; status engine (`up`, `down`,
  `degraded`, `unknown`, `maintenance`) with uptime, latency and full status history.
- **Notifications**: webhook (HMAC-signed), Discord, Slack and Telegram channels for
  asset/monitor/agent changes, DDoS attacks, storage thresholds and failed backups, with
  burst grouping.
- **Topology**: interactive graph (internet → locations → servers → VMs → containers,
  plus storage and backup links) with live uplink traffic, ELK automatic layout and saved
  layouts.
- **Dashboard and TV mode**: overview with problems, bandwidth, IPAM, storage, backups
  and DDoS; full-screen kiosk view at `/tv` with read-only kiosk tokens and optional
  outage chime (`?sound=1`).
- **Integrations**: Proxmox VE (agentless cluster sync with token + TLS fingerprint
  pinning), anti-DDoS from OVHcloud (API), generic HTTP JSON APIs (field mapping) and
  signed inbound webhooks.
- **Access management**: users, roles (admin, operator, viewer + custom) built from
  fine-grained permissions, argon2id passwords, TOTP 2FA with recovery codes (optionally
  mandatory), session management, scoped API tokens, kiosk tokens, full audit log,
  first-run setup token.
- **Agent** (`infradash-agent`): static amd64/arm64 binary, outbound-only HTTPS push,
  collectors for host, network, filesystems, Docker, Proxmox VE (local read-only API
  token, pinned certificate) and ZFS pools; subcommands `run`, `enroll`, `check`,
  `status`, `version` and `configure` (edits the Docker/Proxmox settings of an existing
  `agent.yaml` without changing its mode or owner; `--json` prints the settings without
  secrets).
- **Installers**: one-line `install.sh` served by the server at `/install.sh` and a
  premium full-screen TUI installer (`--premium`), both idempotent, checksum-verified,
  with uninstall support, automatic Proxmox token creation and a re-runnable "Agent
  settings" step.
- **Proxmox hybrid model**: the agent on a node reads its local API with a read-only
  token, or the server polls a cluster remotely (agentless); both create the same assets
  through a shared external-reference format, never duplicates, and in-guest agents are
  auto-linked to their VM (MAC address match, then hostname).
- **Web UI**: React 19 SPA in English and French, dark and light themes, keyboard command
  palette, global search, realtime updates over WebSocket, responsive layouts down to
  phones.
- **Packaging**: multi-stage `Dockerfile` (distroless, non-root, multi-arch),
  `deploy/docker-compose.yml` with PostgreSQL 17, Caddy and Nginx reverse-proxy examples,
  hardened systemd unit for the agent.
- **CI/CD**: GitHub Actions for Go (vet, race tests with PostgreSQL), web checks,
  ShellCheck, Docker build and compose smoke test, CodeQL, tagged releases (binaries,
  checksums, multi-arch image on ghcr.io with SBOM and provenance), Dependabot.
- **Documentation**: architecture, REST API contract, agent protocol, deployment,
  security (threat model and hardening checklist), development and troubleshooting
  guides.

### Security

- **Discovery is bound to the reporter's identity (RF-01).** Proxmox guests, storages and
  disks are only accepted from a server asset bound to that Proxmox node
  (`pve:<cluster>:node:<node>`, trust on first use); node-local storage only from its own
  node, shared storage and guests from any node of the same cluster. In-guest agents never
  bind, `collect_proxmox=false` is enforced server-side, and forged `pve:` references are
  rejected. An address only moves to another asset when its holder is the reporter (or a
  child), in the reporter's cluster, or no longer attended. An agent can no longer take
  over, falsify or delete other hosts' guests, containers, pools or addresses.
- **Docker containers are host-local (RF-01).** Their `external_ref` is now
  `agent:<asset_id>:docker:<id>` (migration 00008 rewrites existing rows), so a container
  is never re-parented or deleted by another host.
- **Integration secrets follow their destination (RF-02).** `PATCH /integrations/{id}`
  that changes a URL field (Proxmox `base_url`, generic HTTP `url`…) without re-sending
  every stored secret is refused with `422 secrets.<key>`; the web form asks for the
  secrets again.
- **Enrollment token kept out of argv (RF-10).** The install one-liner is now
  `(echo INFRADASH_ENROLL_TOKEN=<secret>; curl -fsSL <server>/install.sh) | sudo bash -s`
  (premium: `… -- --premium`): the token never appears in the process list or in sudo's
  log. `--token` still works but warns.

### Fixed

- Bandwidth history: the 7d and 30d statistics and chart used only the last 60 hours;
  they now cover the whole window (RF-03).
- Discovery takes the shared IPAM link lock before linking addresses, so it no longer
  races with subnet creation or deletion (RF-04).
- IPAM allocation, `/free` and `/slots` on a parent subnet skip the network, broadcast,
  IPv6 anycast and gateway addresses of nested subnets (RF-05).
- `disk_bytes` of agent hosts skips network filesystems and counts each ZFS pool once,
  like the live disk total (RF-06).
- Live migration between two agent-monitored nodes no longer marks the VM missing (false
  DOWN alert): a guest absent from its node's list gets a 3-minute grace period
  (`assets.absent_since`, migration 00008) (RF-07).
- Deleting an asset that measures a backup target no longer fails with `422`: the target
  becomes manual and keeps its last capacity (migration 00009).
- Agent unit: `ProtectHome=read-only` instead of `true`, so a separate `/home` filesystem
  is reported with its real size; mounts masked by a sandbox are skipped instead of
  reported with wrong sizes (RF-08).
- Proxmox nodes with a custom or ACME certificate: the installers pin the certificate
  `pveproxy` serves (`pveproxy-ssl.pem` when present, else `pve-ssl.pem`) and re-pin it on
  every re-run; a pin mismatch error now says to re-run the installer (RF-09).
- A failed `--reenroll` no longer deletes the Proxmox API token the running agent uses:
  the installers enroll first, then create or rotate the token (RF-11).
- Re-running an installer with `--docker` or `--proxmox` now updates `agent.yaml`
  (new "Agent settings" step); a deleted Proxmox token is re-created (RF-12).
- `install.sh --premium` works on hosts with `/tmp` mounted `noexec` (RF-13).
- Web: "All up" is only shown when every asset is up; the IPAM page shows "N free of M
  usable" consistent with the dashboard; the top bar shows the full asset trail.

### Changed

- **Complete rewrite — no upgrade path from 2.x.** The Next.js/Express/Prisma stack, its
  PostgreSQL schema, JWT authentication and the 2D canvas workspace are removed; the data
  model, API surface and authentication are incompatible. Deploy 3.x fresh (see
  `deploy/`) and re-create locations and assets; the old database is not migrated.
- Upgrade notes within the 3.x line: copy the new install one-liner from the UI (old
  `--token` commands still work); re-run the installer on existing agent hosts to get the
  new unit and the served Proxmox certificate pin; API clients matching Docker containers
  by `external_ref` must use the `agent:<asset_id>:docker:<id>` form; changing an
  integration URL requires re-entering its secrets.

### Removed

- The Next.js 14 frontend, Express backend, Prisma ORM and Node.js monitoring agent of
  versions 1.x/2.x, including JWT authentication and the ReactFlow 2D canvas (replaced by
  the server-rendered SPA and the topology graph).

### Known limitations

- After an ACME renewal of a Proxmox node certificate, the agent cannot re-pin it by
  itself (it cannot read `/etc/pve`): re-run the installer on the node.
- Proxmox node binding is trust on first use, and node renames or cluster joins are not
  followed (re-create the asset and re-enroll). A nested Proxmox VE inside a VM is only
  discovered through the integration.
- On Proxmox VE 8, VM IP addresses need `VM.Monitor`, which the read-only `PVEAuditor`
  token does not have; VMs are listed without IPs unless the operator grants it.
- The hardened agent unit hides `/dev/zfs`: raw ZFS pools on non-Proxmox hosts need a
  systemd drop-in (see docs/agent-protocol.md).
- Rate limiters, realtime tickets and notification damping are in memory: run a single
  server instance.
- Anti-DDoS: OVH attacks usually have no peak figures (the statistics endpoint left the
  public API), and IPv6 attacks are not reported by OVH.
- No built-in rotation of `INFRADASH_SECRET_KEY`.

## [2.0.0] - 2026-07-14

Second version of the original Next.js stack, published as `main` with the tag `V1`
remaining on the first release.

### Added

- Onboarding flow for first-run setup.
- Monitoring agent (`monitoring-agent/`) reporting host and disk information to the
  backend.
- Docker deployment fixed and documented via `docker-compose.yml`.

### Fixed

- Disk detection of the monitoring agent when disks cannot be fetched.
- Dashboard layout saving and canvas position reset.
- Network (uplink) counting.

## [1.0.0] - 2026-03-31

First public release, under the GPL 3.0 license.

### Added

- **Visual workspace**: 2D canvas (ReactFlow) to arrange infrastructure, hierarchical
  internet → servers → VMs view, colored uplinks, layouts saved per user.
- **Infrastructure management**: servers, VMs, disks (HDD/SSD/NVMe), IP addresses with
  status and type, network connections with bandwidth and colors.
- **Access control**: JWT authentication, admin/operator/viewer roles, admin-only
  registration.
- **UI**: glassmorphism dark theme, responsive layout, collapsible sidebar, TanStack
  Query for data fetching.
- **Stack**: Next.js 14, TypeScript, Prisma, PostgreSQL 16, Express backend.

[Unreleased]: https://github.com/M4xyll/InfraDash/compare/v3.8.0...HEAD
[3.8.0]: https://github.com/M4xyll/InfraDash/compare/v3.7.0...v3.8.0
[3.7.0]: https://github.com/M4xyll/InfraDash/compare/v3.6.0...v3.7.0
[3.6.0]: https://github.com/M4xyll/InfraDash/compare/v3.5.0...v3.6.0
[3.5.0]: https://github.com/M4xyll/InfraDash/compare/v3.4.4...v3.5.0
[3.4.4]: https://github.com/M4xyll/InfraDash/compare/v3.4.3...v3.4.4
[3.4.3]: https://github.com/M4xyll/InfraDash/compare/v3.4.2...v3.4.3
[3.4.2]: https://github.com/M4xyll/InfraDash/compare/v3.4.1...v3.4.2
[3.4.1]: https://github.com/M4xyll/InfraDash/compare/v3.4.0...v3.4.1
[3.4.0]: https://github.com/M4xyll/InfraDash/compare/v3.3.1...v3.4.0
[3.3.1]: https://github.com/M4xyll/InfraDash/compare/v3.3.0...v3.3.1
[3.3.0]: https://github.com/M4xyll/InfraDash/compare/v3.2.1...v3.3.0
[3.2.1]: https://github.com/M4xyll/InfraDash/compare/v3.2.0...v3.2.1
[3.2.0]: https://github.com/M4xyll/InfraDash/compare/v3.1.0...v3.2.0
[3.1.0]: https://github.com/M4xyll/InfraDash/compare/V3...v3.1.0
[3.0.0]: https://github.com/M4xyll/InfraDash/compare/V2...V3
[2.0.0]: https://github.com/M4xyll/InfraDash/compare/V1...V2
[1.0.0]: https://github.com/M4xyll/InfraDash/tree/V1
