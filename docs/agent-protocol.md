# Agent protocol, agent runtime and installers

Wire types: `pkg/protocol` (Go, shared by agent and server). This document specifies
behaviour. Everything here is normative for the `telemetry` server module, the agent
(`internal/agent`, `cmd/infradash-agent`) and both installers.

## 1. Endpoints

| Method | Path | Auth | Body → Response |
|---|---|---|---|
| POST | `/api/agent/v1/enroll` | enrollment token in body | `EnrollRequest` → `201 EnrollResponse` |
| POST | `/api/agent/v1/report` | `Authorization: Bearer ida_…` | `Report` → `200 ReportResponse` |
| GET | `/api/agent/v1/download/{os}/{arch}/{binary}` | public | binary file (`binary` ∈ `infradash-agent`, `infradash-installer`; `os`=`linux`; `arch` ∈ `amd64`, `arm64`) |
| GET | `/api/agent/v1/download/checksums.txt` | public | `sha256sum` format lines `<hex>  <os>-<arch>-<binary>` |
| GET | `/api/agent/v1/version` | public | `{"version":"x.y.z","protocol_version":1}` |
| GET | `/api/agent/v1/update?os=&arch=` | `Authorization: Bearer ida_…` | `UpdateInfo` → `200`, `404` when no binary is deployed for the platform. `UpdateInfo = {"version","protocol_version","download_url","sha256","size"}`; the agent compares `version` with its own build, downloads `download_url` and verifies `sha256` before replacing its binary in place (self-update). `os`/`arch` default to `linux`/`amd64`. |
| GET | `/install.sh` | public | the simple installer, with `__INFRADASH_SERVER_URL__` replaced by the server public URL (`500` when no shell-safe URL is known: set `INFRADASH_PUBLIC_URL`) |

* Requests may be gzip-compressed (`Content-Encoding: gzip`); the server enforces
  `MaxReportBytes` **after** decompression (protects against zip bombs).
* `enroll` is rate limited per IP (10/min). `report` is rate limited per agent
  (4× the agent's configured rate, burst 8).
* Body limits: `enroll` 1 MiB; `report` `MaxReportBytes` (4 MiB) after decompression. Live
  lists over the protocol limits (`metrics.interfaces` > `MaxInterfaces`, `guests` >
  `MaxGuests + MaxContainers`) are **trimmed**; oversized **inventory** lists are refused with
  `413` (they are authoritative, so never truncated) and the agent resends without inventory.
* Downloads are served from the server's `INFRADASH_DIST_DIR`; only the allow-listed
  `<os>-<arch>-<binary>` names exist, anything else is a JSON `404`. Binaries listed in
  `checksums.txt` but missing on disk are left out of `GET /api/v1/agents/install-info`.
* Errors use `{"error":{"code","message"}}`. Codes the agent must handle:
  `unauthorized` (401: token revoked/unknown → stop reporting, log loudly, retry every
  5 min in case of re-enrolment), `unsupported_protocol` (426), `rate_limited` (429,
  honour `Retry-After`), `payload_too_large` (413 → send report without inventory).

### Units

| Field family | Unit |
|---|---|
| `*_bps` (`net_rx_bps`, `rx_bps`, `disk_read_bps`…) | **bits** per second (disk rates too) |
| `memory_*`, `swap_*`, `disk_*` (host), `total`/`used` (filesystems, pools), `size_bytes`, `*_max` (guests), `rx_bytes`/`tx_bytes` | bytes (`rx_bytes`/`tx_bytes` are cumulative counters) |
| `HostMetrics.cpu_percent` | 0–100 over all cores (the server clamps to 0–100) |
| `GuestReport.cpu_percent` | Docker: 100 = one core, so it may exceed 100; Proxmox guests: share of the guest's vCPUs, 0–100 |
| `speed_mbps` | megabits per second, 0 when unknown |
| `uptime_seconds`, `*_interval_seconds` | seconds |
| Timestamps | RFC 3339 UTC; the server stores **its own** receive time, the agent clock is informational |

Humans enter link capacities in Mbps (`bandwidth_capacity_mbps`); the server converts when
computing `usage_pct`.

## 2. Enrollment

1. An admin creates an **enrollment token** in the UI (`ide_` + 40 base62, default
   expiry 24 h, `max_uses` default 1). Optional binding: existing asset, or kind
   `vm` + parent server, or location.
2. The agent sends `EnrollRequest`. The server, in one transaction:
   * hashes the token (SHA-256), loads it `FOR UPDATE`, rejects if unknown, revoked,
     expired, or `use_count >= max_uses` (all → `401 invalid_token`, identical message);
   * resolves the target asset:
     1. token-bound `asset_id`, else
     2. **auto-link a VM**: a discovered VM (`source='proxmox'`, no active agent) whose MAC
        addresses (`asset_interfaces.mac` or `ip_addresses.mac`, case-insensitive) intersect
        `mac_addresses`, else one whose name/hostname equals `host.hostname`
        (case-insensitive) — only if exactly one candidate, else
     3. **auto-link a Proxmox node** (server tokens): a server created by the agentless
        integration (`source='proxmox'`, no active agent) whose name or hostname equals
        `host.hostname` — only if exactly one candidate (audit link `proxmox_node`), else
     4. create a new asset (`kind` from token, default `server`; `name=hostname`,
        `source='agent'`, `parent_id`/`location_id` from token);
   * rejects if that asset already has an **active** agent (`409 conflict`);
   * creates the `agents` row with a new secret `ida_…` (SHA-256 stored), increments
     `use_count`, writes audit `agent.enroll`;
   * returns the secret once.
3. The agent writes the secret to its config file (mode `0600`) and starts reporting.

Failed enrollments are audited too (`agent.enroll`, `success=false`, actor `anonymous`, reason
`invalid_token` or `asset_has_active_agent`). MAC matching relies on the network cards discovery
records for each VM without an agent of its own: the configured cards (`Guest.nics`, `netN` name +
MAC, read from the guest config) become the VM's `asset_interfaces` rows (`is_virtual=true`), so a
VM is linked by MAC even when its guest agent reports no IP (see
[§6 Proxmox VE 8](#proxmox-ve-8-guest-agent-privileges)). Older agents only send
`mac_addresses` (recorded as `nic0`, `nic1`…); guest IP rows also carry the MAC when the guest has
a single card. A VM whose cards are unknown is linked by hostname only.

## 3. Reporting

* Every `report_interval_seconds` (default 10 s) the agent sends a `Report` with live
  `metrics` and `guests` live metrics.
* `inventory` is included: at startup, every `inventory_interval_seconds` (default
  300 s), when the hash of the collected inventory changed since last sent (checked
  every 60 s), or when the previous response had `request_inventory=true`.
* `disks` (SMART health of the physical disks, agent with the `smart` capability only)
  is included with every report from a cached snapshot refreshed at most every 5 min.
  It is deliberately **not** part of the inventory hash: temperatures change every
  tick and would force inventory resends.
* The server responds with the current `AgentConfig` (editable in the UI). The agent
  applies a changed interval immediately. The response may carry `smart_tests[]`
  (`{id, device, type}` with type `short`|`long`): self-tests the UI requested. The
  agent starts them (`smartctl -t <type> <device>`, one goroutine per device,
  backgrounded — starting must not delay the report loop) and ignores the ids.
  Each request is delivered **once** (mark-on-delivery): a response lost in transit
  loses its tests; the drive logs the result in its self-test log, which later
  reports carry back to the server.
* Network failures: exponential backoff (1 s → 60 s, jitter), metrics are **not**
  buffered beyond the latest sample (dashboards are real-time; history gaps are
  acceptable), but the next successful report forces inventory if the previous
  inventory send failed.

### Server processing of a report (telemetry module)

1. Authenticate (hash bearer → `agents.token_hash`, `status='active'`), check
   `protocol_version` ∈ [`MinSupportedVersion`, `Version`].
2. Update `agents.last_seen_at`, `last_ip` (kept when the client IP is unknown), `version`,
   `capabilities` (only when the report carries them); if it was offline, publish
   `agent.connection_changed` (online). Reports do not change `agents.updated_at`.
3. Insert a `metric_samples` row for the agent's asset (timestamp = **server time**,
   truncated to the second; the agent clock is informational only). Update the
   in-memory live cache; publish `metrics.live`.
4. If `inventory` present → reconcile (§6) in a transaction, then publish
   `asset.created/updated/deleted` for changed assets. The agent row's hostname, OS, arch
   and machine id are copied from the inventory only after a successful reconciliation.
   Inventory runs **before** steps 5–6 so interfaces and guests it creates get their rates
   and metrics from the same report. A report carrying an inventory always gets
   `request_inventory=false`, even when reconciliation failed (no resend loop; the agent
   sends a full inventory every 300 s anyway).
5. **Update** `asset_interfaces` rates from `metrics.interfaces` (update-only: rows are
   defined by the inventory; interfaces unknown to it are ignored).
6. For each `guests[]` entry whose `external_ref` maps to an asset placed under the
   reporting asset (Docker references are first namespaced with the reporting asset id,
   like inventories store them, §5): insert a `metric_samples` row for that asset and update the live cache
   (guest `memory_total`/`cpu_percent` → `mem_total`/`cpu_pct`), update
   `assets.discovered_state` if changed. Guests whose own in-guest agent is online only get
   their state updated (no sample), so the two sources do not alternate.
7. **SMART**: store `disks[]` in `asset_disks` (upsert per device), then resolve pending
   self-test requests against the newest self-test log entry of each reported disk: an
   entry with the requested type and device, stamped within 2 h of the disk's current
   power-on hours, marks the request `done` ("…without error") or `failed` (anything
   else). Requests unanswered after 24 h become `expired`. The response then carries
   the requests not yet delivered (see above).

## 4. Live cache and bandwidth

The telemetry module keeps an in-memory map `asset_id → latest sample` (TTL 5 min)
used by `/metrics/live`, `/bandwidth/summary`, overview and topology. Every 5 s it
publishes `bandwidth.total` with the sum of `net_rx_bps`/`net_tx_bps` over **servers
only** (kind=`server`; VM traffic already transits the host uplink, so summing VMs
would double count) plus `capacity_mbps` (setting `bandwidth.total_capacity_mbps`, or
the sum of servers' `bandwidth_capacity_mbps` when the setting is 0).

## 5. External references

| Object | Format |
|---|---|
| Proxmox node | `pve:<cluster_id>:node:<node>` |
| Proxmox VM | `pve:<cluster_id>:qemu:<vmid>` |
| Proxmox LXC | `pve:<cluster_id>:lxc:<vmid>` |
| Proxmox storage | `pve:<cluster_id>:storage:<node>:<storage>` or `pve:<cluster_id>:storage:shared:<storage>` |
| Proxmox disk | `pve:<cluster_id>:disk:<volid>` |
| Docker container | `docker:<full container id>` → stored as `agent:<asset_id>:docker:<id>` |
| ZFS pool (non-Proxmox) | `zfs:<pool>` → stored as `agent:<asset_id>:zfs:<pool>` |

`<cluster_id>` = cluster name if clustered, else `standalone-<node>`
(`protocol.ProxmoxClusterID`). Use the helpers in `pkg/protocol/refs.go`; never build
references by hand. Only `pve:` references are global; every other reference is host-local and
namespaced by the server with the reporting asset id (`protocol.NamespacedRef`): Docker ids are
unique per daemon only (cloned VM images share them) and a container never moves between hosts.
Cluster ids, node and storage names never contain `:` (the helpers sanitise them); the server
rejects malformed `pve:` references.

## 6. Inventory reconciliation (server)

Applies to agent inventories **and** the agentless Proxmox integration sync. The
"reporting asset" is the agent's asset (or the node asset for the integration).

**Proxmox identity binding.** Reports are untrusted (a monitored host may be compromised), and
Proxmox references are guessable. Guests, Proxmox storages and guest disks are therefore only
accepted within the reporter's **bound identity**: the cluster and node of its asset's node
reference (`external_ref = pve:<cluster_id>:node:<node>`). The integration's node assets are bound
by `EnsureProxmoxNode`; an agent's **server** asset is bound by its first inventory carrying a
Proxmox identity (step 1, trust on first use) — an in-guest agent (`kind='vm'`) is never a node.
An agent is trusted only while it keeps reporting that same identity, and not at all when an
administrator disabled its Proxmox collection (`collect_proxmox=false`, enforced server-side).
Within the bound cluster, any node may report any guest of the cluster (live migration: Proxmox
cluster members share `/etc/pve` and root SSH trust anyway), node-local storages
(`…:storage:<node>:…`) only by their node, shared storages by any node. Everything else in the
report (guests, storages, disks of another cluster or node, or of an unbound reporter) is ignored
and logged as a warning. An agent whose server asset could not take the node reference because
another asset holds it (typically the integration's node asset, when the enrollment auto-link did not
match the hostname) stays unbound: enroll it onto that asset instead (enrollment token bound to it).

**Deleted assets (tombstones).** Deleting a discovered container or guest from the inventory UI,
or a discovered storage pool from the storage UI, records its `external_ref` in
`deleted_discovered_assets`: the reconciliation below never re-creates a tombstoned reference.
Deleting through the UI is therefore how an entity an agent keeps reporting is made to stay
deleted. Tombstones are keyed by reference only: a **server** asset is never tombstoned
(deleting it lets the agent re-enroll or the integration re-create the node), and the same
Docker id on another host is unaffected (container references are namespaced per host, §5).

1. **Host facts**: update the reporting asset's `hostname`, `os`
   (`platform platform_version`), `cpu_model`, `cpu_cores` (threads), `memory_bytes`,
   `disk_bytes` (local disk space, the rule of the live `disk_total`: `protocol.DiskTotals`
   skips network filesystems and counts each ZFS pool once — the datasets' used space plus the
   pool's available space — over the reported filesystems) — only when the asset's `source` is
   not `manual` **or** the field is currently empty/null (never overwrite user-entered values;
   empty or zero reported values never erase anything).
   If `hypervisor=proxmox` set `assets.hypervisor='proxmox'` (even on manual assets: it is
   a detected fact) and, if the asset is a server without `external_ref`, set it to the node ref
   — this binds it (when another asset already holds that ref, the reporting asset keeps `NULL`
   and stays unbound).
2. **Interfaces / filesystems**: replace the asset's rows in `asset_interfaces` /
   `asset_filesystems` with the reported lists.
3. **Guests** (`guests_complete=true` and a bound reporter only): for each guest of the bound
   cluster, upsert an asset by `external_ref`: `kind='vm'`, `subtype` = `vm` for qemu / `lxc`
   for lxc, `parent_id` = reporting asset (moves it from another node of the cluster if it
   migrated), `source='proxmox'`, runtime fields (`name` only on create, `cpu_cores`,
   `memory_bytes`, `disk_bytes`, `discovered_state`, `os` if empty). Templates are skipped.
   Previously discovered guests under this parent (`source='proxmox'`) that are absent, or that
   became templates, start an **absence grace period** (`assets.absent_since`, 3 minutes): they
   are set `discovered_state='missing'` (never auto-deleted) by the first complete list of their
   node after the grace, unless reported again meanwhile — by their node or, after a live
   migration, by the destination node, which ends the grace. The source node of a migration
   often reports before the destination: marking the guest missing at once would raise a false
   DOWN/UP pair. A guest that really vanished is thus marked missing within one full inventory
   interval (300 s) of the grace. `name`, `subtype` and `location_id` (copied from the reporting
   asset) are applied **on create only**, so user edits survive. A guest that has its own active
   agent keeps the `cpu_cores`/`memory_bytes`/`disk_bytes` reported from inside (the node only
   updates its parent and state).
4. **Containers** (`containers_complete=true` only): upsert by the namespaced
   `external_ref` (§5) with `kind='container'`, `subtype='docker'`, `parent_id` = reporting
   asset, `source='agent'`, `image`, `name`, `discovered_state=state`. A container is never
   re-parented: another host reporting the same Docker id gets its own row. Previously
   discovered containers under this parent (`source='agent'`) that are absent → **deleted**
   (containers are ephemeral; live cache entries are dropped and `asset.deleted` published).
5. **Storage** (`storage_complete=true` only): upsert `storage_pools` by external_ref
   (namespaced when not globally unique; Proxmox storages only within the bound identity) with
   `asset_id` = reporting asset (NULL for shared Proxmox storages), `source` (`proxmox` for pve
   refs else `agent`), `total_bytes`, `used_bytes`, `type`, `shared`, `content`, `enabled`.
   Absent pools previously reported by this asset → deleted. Guest disks (bound reporters only,
   disks and storages of the bound identity) → upsert `storage_allocations` (`pool` by
   `storage_ref`, `asset` by guest ref, `size_bytes`); absent → deleted, and a complete guest
   list also drops the allocations of its guests marked `missing` (not of guests still within
   their grace period). Absent pools are only deleted within the sources the reporter owns
   (`proxmox` for a bound integration node; `agent`, plus `proxmox` when bound, for agents), so
   two reporters of one node never undo each other.
   Agents must send `storage_complete=false` (and `guests_complete=false`) when the Proxmox
   collector is disabled or failed, even if ZFS succeeded.
6. **IP addresses**: for each non-loopback, non-link-local address of the host
   interfaces (and guests' `ip_addresses` for their VM asset): if it falls inside a
   known `ip_subnets` row, upsert `ip_addresses(status='assigned', source='agent',
   asset_id, interface_name, mac, subnet_id=most specific subnet)` — **unless** a
   row exists with `source='manual'` (never touch it). Agent-sourced rows for this
   asset that are no longer reported → deleted. Addresses outside known subnets are
   ignored (avoids flooding IPAM with docker bridge addresses). Rows are written with
   `source='agent'` (guest addresses found through Proxmox included) and never set
   `is_primary`. An address held by another asset's discovered row moves to the reported asset
   only when its holder is the reporter itself or one of its children, an asset of the
   reporter's bound Proxmox cluster (re-addressed guest, sibling node), or no longer attended
   (no online agent, and not a discovered guest still present on its node, e.g. `missing`);
   otherwise the holder keeps it until its own reporter drops it, so a host cannot take the
   addresses of other monitored assets by listing them on its interfaces.
   A guest's addresses are reconciled only when it reports **at least one** address: guest
   agent lookups are best effort, so an empty list means "unknown", not "released".
   The link to the most specific subnet is taken under the IPAM link lock
   (`pg_advisory_xact_lock_shared(db.IPAMLinkLockNS, 0)`, the lock subnet creation and deletion
   take exclusively) so a concurrent subnet change cannot mislink rows nor fail the inventory.
7. **Backup targets** with `capacity_source='agent'` and `asset_id` = reporting asset:
   copy `total`/`used` of the filesystem whose mountpoint equals `mountpoint` (compared
   after path cleaning), set `capacity_updated_at`.

Reporter scoping: the agentless integration (reporter `proxmox`) never reconciles
containers, interfaces or filesystems, and skips host facts for a node that has an active
agent (or is offline). Guests are only reconciled under a bound `server` asset; containers under
a `server` or `vm` asset (Docker in a VM is fine; a Proxmox VE nested in a VM is discovered through
the agentless integration, not its agent). Ingestion is system-driven and writes no audit entries.

Known limitations:
* two **standalone** Proxmox hosts with the same node name (e.g. `pve`) produce the same
  references (`pve:standalone-pve:…`) and collide; name nodes uniquely.
* a node's binding is not followed when its identity changes (node renamed, standalone node
  joining a cluster): its agent's Proxmox data is then ignored, with a warning naming both
  references, until the node asset is re-created: delete it (its guests go with it) and
  re-enroll the agent (`--reenroll`); the new asset binds the new identity. Following identity
  changes automatically would let a compromised node move itself into another cluster.
* binding by first use: a server not yet bound can claim any node reference no asset holds yet,
  and so the guests of that cluster. Bind nodes early (enroll their agents or connect the
  integration), and disable Proxmox collection on agents of hosts that are not Proxmox nodes.

### Proxmox VE 8 guest-agent privileges

Guest IPs come from `GET /nodes/{node}/qemu/{vmid}/agent/network-get-interfaces` (and LXC
interfaces). On Proxmox VE 8 that endpoint requires `VM.Monitor`, which the `PVEAuditor`
role used by the installers does **not** include: QEMU guests are then reported without IP
addresses (best effort, no error). `VM.Monitor` also grants QEMU monitor access, so the
installers never add it; operators may (see `docs/deployment.md`). Proxmox VE 9 replaced it
with `VM.GuestAgent.Audit`, which `PVEAuditor` includes.

## 7. Agent runtime (`infradash-agent`)

### CLI

```
infradash-agent run       [--config /etc/infradash-agent/agent.yaml]   # foreground service loop
infradash-agent enroll    --server URL [--token ide_…] [--name NAME] [--insecure-http]
                          [--tls-fingerprint HEX] [--docker=true|false] [--proxmox=auto|true|false]
                          [--proxmox-url URL] [--proxmox-token-id ID] [--proxmox-fingerprint HEX]
                          [--config PATH] [--force]
infradash-agent configure [--config PATH] [--json] [--docker=true|false] [--proxmox=auto|true|false]
                          [--proxmox-url URL] [--proxmox-token-id ID] [--proxmox-fingerprint HEX]
infradash-agent check     [--config PATH]   # validate config, print collected data, test connectivity
infradash-agent status    [--config PATH] [--json]   # enrollment + last report state (from state file)
infradash-agent version   [--json]
```

* The enrollment token is read from `--token` **or** the environment variable
  `INFRADASH_ENROLL_TOKEN` (installers always use the variable so the token never shows
  in the process list). The Proxmox token secret is read **only** from
  `INFRADASH_PROXMOX_TOKEN_SECRET` (for `enroll` and `configure --proxmox-token-id`).
* `enroll` writes the **complete** config file (server, agent credentials, TLS, collectors,
  Proxmox section) atomically (temp file + fsync + rename), mode `0600`. It refuses to
  overwrite an existing enrolled config unless `--force`. Installers then set ownership
  `root:infradash-agent` and mode `0640`: the agent can read but never modify its config.
* `configure` changes the collector settings of an **existing** config (run as root by the
  installers on every run, so `--docker`/`--proxmox` choices reach `agent.yaml` without a new
  enrollment). Only the flags given are applied; the result is validated; nothing is
  written when nothing changes; otherwise the file is replaced atomically keeping its mode
  and owner (`root:infradash-agent 0640`). `--proxmox-token-id ID` needs the secret in
  `INFRADASH_PROXMOX_TOKEN_SECRET` (an empty ID removes the token). Without setting flags it
  only prints the settings. `--json` prints them without any secret:
  `{"changed": string[], "docker": bool, "proxmox": "auto"|"true"|"false", "proxmox_url": "",
  "proxmox_token_id": "", "proxmox_token": bool /* id and secret configured */,
  "proxmox_fingerprint_sha256": ""}`. Restart the agent to apply a change (installers do).
* `status --json` prints `{"enrolled": bool, "agent_id": "", "asset_id": "", "server_url": "",
  "last_report_at": ts|null, "last_success": bool, "last_error": "", "last_inventory_at": ts|null,
  "version": ""}` and always exits 0 (installers poll it to verify the first report).
  State file: `/var/lib/infradash-agent/state.json` (written by `run` only).
* `version --json` prints `{"version": "", "protocol_version": 1, "go": "", "os": "", "arch": ""}`.

### Config file (`/etc/infradash-agent/agent.yaml`, owner `root:infradash-agent`, mode `0640`)

```yaml
server_url: https://dash.example.com
agent_id: 3f1c…
agent_token: ida_…             # secret
tls:
  fingerprint_sha256: ""       # optional pin of the server leaf certificate (hex, colons optional)
  insecure_http: false         # must be true to allow http:// server_url
collectors:
  docker: true                 # also requires access to /var/run/docker.sock
  docker_socket: /var/run/docker.sock
  proxmox: auto                # auto | true | false
proxmox:
  url: https://127.0.0.1:8006
  token_id: infradash@pve!agent
  token_secret: …              # secret
  fingerprint_sha256: …        # pinned certificate pveproxy serves (see §8 step 6), re-pinned on re-runs
log_level: info
state_file: /var/lib/infradash-agent/state.json
```

Server-pushed `AgentConfig` overrides intervals and disables collectors (`collect_docker
=false` wins over the local file; the local file can only further restrict).

### Collectors (gopsutil v4 + raw HTTP)

* **host**: `HostInfo` (hostname, platform, kernel, virtualization, machine-id, CPU,
  memory, boot time, primary IP = source IP of default route).
* **cpu/mem/load/swap/uptime/processes**.
* **filesystems**: exclude pseudo/virtual filesystems (tmpfs, devtmpfs, overlay,
  squashfs, proc, sysfs, cgroup*, nsfs, fuse.*, ...) and bind duplicates (same device).
* **network**: per-interface counters → rates (bits/s) from deltas between ticks
  (handle counter resets/wraps → rate 0 for that tick); uplink = interface(s) carrying a
  default route (parse `/proc/net/route` and `/proc/net/ipv6_route`); virtual
  detection via `/sys/class/net/<if>/device` absence or name patterns (veth, docker,
  br-, virbr, tap, fwbr, fwpr, fwln, vmbr, bond, lo).
* **docker** (when socket accessible): `GET /containers/json?all=1` over the unix
  socket using `net/http` (no Docker SDK); live stats for running containers via
  `GET /containers/{id}/stats?stream=false&one-shot=true` with a concurrency limit of
  4 and a total budget of 3 s per tick (skip stats that don't fit).
* **proxmox** (when `/etc/pve` exists and token configured): via `pkg/proxmox` against
  the local API — cluster id, local node, guests on **this node only**, guest
  configs (MACs, disks), IPs (QEMU guest agent / LXC interfaces, best effort with 2 s
  timeout each), storages, guest live metrics (`cpu`, `mem`, `netin`/`netout` counter
  deltas → bps).
* **zfs** (when `zpool` binary exists): `zpool list -Hp -o name,size,alloc`.
* **smart** (when `smartctl` exists): disks from `lsblk -dn -o PATH,TYPE --json`
  (TYPE=disk, max 64), each queried with `smartctl --json -H -A -l selftest <dev>`
  (a non-zero exit is tolerated as long as JSON is printed: smartctl sets bits for
  failing health/attributes). Health, model, serial, temperature, power-on hours and
  the newest self-test log entry are reported; the snapshot is cached and refreshed at
  most every 5 min (immediately after a test is started). Self-tests are started with
  `smartctl -t short|long <dev>` (asynchronous on the drive itself). smartctl usually
  needs root for the attributes — the agent service runs as root; without root the
  health stays `unknown` and the report continues.

Every collector is isolated: a failure is logged (rate-limited) and yields
`*_complete=false` without breaking the report.

### Filesystem layout & service

| Path | Content |
|---|---|
| `/usr/local/bin/infradash-agent` | binary (0755 root) |
| `/etc/infradash-agent/agent.yaml` | config (secrets) |
| `/var/lib/infradash-agent/` | state (0750) |
| `/etc/systemd/system/infradash-agent.service` | unit (below) |

```ini
[Unit]
Description=InfraDash agent
Documentation=https://github.com/M4xyll/InfraDash
After=network-online.target
Wants=network-online.target

[Service]
User=infradash-agent
Group=infradash-agent
# The installer adds "docker" only if the user opted in (systemd does not
# allow trailing comments, so the note lives on its own line).
SupplementaryGroups=
ExecStart=/usr/local/bin/infradash-agent run --config /etc/infradash-agent/agent.yaml
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
# read-only, not true: statfs must see the real /home filesystem (disk sizes)
ProtectHome=read-only
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
ProtectClock=true
ProtectHostname=true
RestrictSUIDSGID=true
RestrictNamespaces=true
LockPersonality=true
MemoryDenyWriteExecute=true
RestrictRealtime=true
SystemCallArchitectures=native
CapabilityBoundingSet=
AmbientCapabilities=
ReadWritePaths=/var/lib/infradash-agent
StateDirectory=infradash-agent
UMask=0077

[Install]
WantedBy=multi-user.target
```

`ProtectHome=read-only` rather than `true`: the filesystem collector lists mounts from the
host's mount table (`/proc/1/mountinfo`) but `statfs()`s them inside the service's mount
namespace, where `ProtectHome=true` replaces `/home`, `/root` and `/run/user` with an empty
tmpfs-backed directory, so a separate `/home` filesystem was reported with wrong sizes (and
skewed `disk_bytes`). `read-only` keeps the agent from writing there while statfs sees the
real filesystem. As a second guard, the collector skips any mount the host lists as a real
filesystem but that statfs reports as tmpfs/ramfs (masked by a sandbox:
`ProtectHome=true`, `InaccessiblePaths=` in a drop-in…) and `check` prints it as "hidden from
the agent by its service sandbox" instead of sending wrong sizes. The three copies of the unit
(`deploy/install.sh`, `internal/installer/steps/unit.go`, `deploy/systemd/`) are kept
identical by a test.

#### ZFS and PrivateDevices

`PrivateDevices=true` gives the agent a minimal `/dev` without `/dev/zfs`, so `zpool` cannot
work: the ZFS collector detects this at start-up and reports itself *unavailable* (status
in `infradash-agent check`), which never blocks the other storage sources. Proxmox storages
on ZFS are still reported through the Proxmox API. To collect raw ZFS pools on a non-Proxmox
host, relax the unit with a drop-in (`systemctl edit infradash-agent`):

```ini
[Service]
PrivateDevices=false
DeviceAllow=/dev/zfs rw
DevicePolicy=closed
```

`DevicePolicy=closed` keeps every other device node inaccessible. Re-running an installer
rewrites the unit but not drop-ins.

## 8. Installers

Both installers perform the same steps and must be **idempotent** (re-running
upgrades the binary, keeps the existing enrollment unless `--reenroll`, and applies
the run's `--docker`/`--proxmox` choices to `agent.yaml`).

1. Pre-flight: root, Linux, systemd present, arch ∈ amd64/arm64, connectivity to
   server (`GET /api/agent/v1/version`), clock skew warning (> 2 min, using the `Date`
   response header).
2. Download `infradash-agent` for the arch from the server, verify SHA-256 against
   `checksums.txt` (abort on mismatch), install to `/usr/local/bin`.
3. Create system user/group `infradash-agent` (no shell, no home).
4. Docker: detect `/var/run/docker.sock`; ask (or `--docker yes|no`) whether to grant
   access (adds the user to the `docker` group, with a warning that this is
   root-equivalent). Declining on a re-run also revokes the membership.
5. Enroll: run `INFRADASH_ENROLL_TOKEN=… infradash-agent enroll --server … [--name …]
   --docker=… --proxmox=auto|false [--insecure-http] [--tls-fingerprint …]` (writes the
   full config, without any Proxmox token). Skipped on re-runs when already enrolled
   (unless `--reenroll`, which passes `--force`). Enrollment comes **before** the Proxmox
   token so that a failed `--reenroll` (expired, used or revoked token, network error)
   aborts before any token is removed: the running agent keeps working.
6. Proxmox (when wanted: `--proxmox yes`, or `auto` on a detected node — `/etc/pve` +
   `pveversion` — unless an earlier run set `collectors.proxmox: false`): create the
   read-only token when the run enrolled or the kept config has none, or when the kept
   `infradash@pve!agent` token no longer exists in Proxmox:
   ```
   pveum user add infradash@pve --comment "InfraDash agent (read-only)"   # ignore "already exists"
   pveum aclmod / -user infradash@pve -role PVEAuditor
   pveum user token remove infradash@pve agent   # only when re-creating
   pveum user token add infradash@pve agent --privsep 0 --output-format json
   ```
   Read `value` from the JSON as `token_secret`. Then pin the certificate **pveproxy
   serves** on port 8006: `/etc/pve/local/pveproxy-ssl.pem` when it exists (custom or
   ACME certificate), else `/etc/pve/local/pve-ssl.pem`. Every run re-pins it, without
   rotating the token and without an enrollment token, so re-running the installer after
   a certificate renewal fixes the pin. A token pointing at a custom (non-local) endpoint
   is left untouched.
7. Agent settings: `[INFRADASH_PROXMOX_TOKEN_SECRET=…] infradash-agent configure --config …
   [--docker=…] [--proxmox=…] [--proxmox-url … --proxmox-token-id … --proxmox-fingerprint …]`
   brings `collectors.docker`, `collectors.proxmox` and the Proxmox token/pin in line with
   the run's choices (only the differing settings are passed; nothing is written when
   nothing changes). The secret travels through the environment only.
8. Secure the configuration: `chown root:infradash-agent` + `chmod 0640` the config file
   (repairs drifted permissions on every run).
9. Write the systemd unit, `systemctl daemon-reload`, `enable --now` (restart on re-runs).
10. Verify: wait up to 30 s for `infradash-agent status` to show a successful report.
11. Print a summary (asset name, dashboard link `<server>/assets/<asset_id>`).

Re-runs: the binary is upgraded, the enrollment kept, `--docker yes|no` and
`--proxmox yes|no` are applied to `agent.yaml`, `--proxmox auto` keeps an earlier explicit
"no", a missing or deleted Proxmox token is re-created, the node certificate is re-pinned,
and with `--reenroll` the token is rotated only after the new enrollment succeeded.

Known limitation: the agent cannot re-pin a renewed Proxmox certificate by itself (it cannot
read `/etc/pve`, whose files are `root:www-data 0640`). After an ACME renewal its Proxmox
collector fails with "the node certificate changed, e.g. renewed: re-run the installer to
pin the new one" until the installer is re-run on the node.

Uninstall: `--uninstall` stops/disables the unit, removes binary, unit, config, state,
user; Proxmox token removal with `--purge-proxmox-token`.

### `install.sh` (simple, served by the server)

```sh
(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s
(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s -- --premium
```

The enrollment token reaches the script as a shell assignment prepended to it on stdin
(`echo` is a builtin, so no process ever has the token in its argv): it never shows in
the argv of `sudo` or `bash`, which every local user can read in `/proc/<pid>/cmdline`
and sudo logs. (`sudo --preserve-env=VAR` is not used: sudo logs the variable's value;
`sudo -E` would import the whole user environment.) It does stay in the user's shell
history and in sudo I/O logs when `log_input` is enabled: tokens are single-use and
expire. Flags go after `-s --`. Without a token on stdin or in `INFRADASH_ENROLL_TOKEN`
the script asks for it on the terminal. `--token ide_…` still works but prints a warning
(the token is then visible to local users).

POSIX-ish bash, `set -euo pipefail`, coloured step output with ✔/✖ markers and a
spinner, no dependency beyond `curl` or `wget`, `sha256sum`, `systemctl`. Flags:
`--token` (discouraged, see above), `--server` (defaults to the URL baked in by the server), `--name`,
`--docker yes|no`, `--proxmox yes|no`, `--insecure-http`, `--tls-fingerprint`,
`--premium` (downloads `infradash-installer` and `exec`s it with the same flags),
`--uninstall`, `--yes` (non-interactive), `--reenroll`.

### `infradash-installer` (premium TUI)

Go + Bubble Tea v2 (`charm.land/bubbletea/v2`), Lip Gloss v2, Bubbles v2, Harmonica
springs. Same flags as `install.sh`. Screens: animated splash → welcome → system
checks (animated checklist) → configuration form (server, token, name, Docker /
Proxmox toggles, pre-filled from flags/detection) → review → installation (step list
with live progress bars and logs) → success (summary card + celebration animation) or
failure (clear error + remediation + log path). Falls back automatically to a plain
line-based mode when stdout is not a TTY, `TERM=dumb`, `NO_COLOR`, or `--plain`;
`--no-animations` disables motion. All install logic lives in
`internal/installer/steps` (UI-agnostic, unit-tested) shared by both modes.
