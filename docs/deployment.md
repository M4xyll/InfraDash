# Deploying InfraDash

This guide covers a production installation with Docker Compose, TLS through a reverse
proxy, agents, Proxmox, backups and upgrades. Configuration reference:
[architecture.md §8](architecture.md#8-configuration-environment). Hardening checklist:
[security.md](security.md#hardening-checklist).

- [1. Requirements](#1-requirements)
- [2. Docker Compose](#2-docker-compose)
- [3. First-run setup](#3-first-run-setup)
- [4. TLS and reverse proxy](#4-tls-and-reverse-proxy)
- [5. Installing agents](#5-installing-agents)
- [6. Proxmox VE](#6-proxmox-ve)
- [7. ICMP monitors](#7-icmp-monitors)
- [8. Backup and restore](#backup-and-restore)
- [9. Upgrading](#9-upgrading)
- [10. Running without Docker](#10-running-without-docker)
- [11. The container image](#11-the-container-image)

## 1. Requirements

| | Minimum | Notes |
|---|---|---|
| Server | 1 vCPU, 1 GiB RAM, 10 GiB disk | Disk use grows with the number of agents and the metric retention (Settings). |
| PostgreSQL | 14+ (uses `date_bin`) | 17 is what the compose file ships and CI tests. |
| Docker | Engine 24+ with Compose v2 | Or run the static binary under systemd ([§10](#10-running-without-docker)). |
| Agent hosts | Linux amd64/arm64 with systemd | `curl` or `wget`, `sha256sum`. Outbound HTTPS to the server only. |
| Network | Users and agents reach the server on 443 (proxy) or 8080 | Agents never listen: nothing is opened on monitored hosts. |

## 2. Docker Compose

```sh
git clone https://github.com/M4xyll/InfraDash.git && cd InfraDash/deploy
cp .env.example .env && chmod 600 .env
sed -i -e "s|^INFRADASH_SECRET_KEY=.*|INFRADASH_SECRET_KEY=$(openssl rand -base64 32)|" \
       -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 32)|" .env
$EDITOR .env          # INFRADASH_PUBLIC_URL, INFRADASH_TRUSTED_PROXIES, image tag
docker compose up -d  # add --build to build the image from source
docker compose ps     # both services "healthy"
```

What [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) sets up:

| Service | Details |
|---|---|
| `postgres` | `postgres:17-alpine`, data in the named volume `pgdata`, health check with `pg_isready`, **no published port** (reachable only on the compose network). |
| `infradash` | Starts once PostgreSQL is healthy. Environment from `.env`, the DSN is built from `POSTGRES_PASSWORD`. Port `8080` published (`INFRADASH_PUBLISH`, e.g. `127.0.0.1:8080` behind a local proxy). Read-only root filesystem, all capabilities dropped (`NET_RAW` is kept in the bounding set, used only if you run the container as root), `net.ipv4.ping_group_range` opened for ICMP monitors, `no-new-privileges`, `restart: unless-stopped`, log rotation. Runs as the distroless `nonroot` user (UID 65532). |

The two secrets:

- `INFRADASH_SECRET_KEY` — 32 random bytes in base64. It encrypts integration
  credentials, notification secrets and TOTP seeds (AES-256-GCM). **Back it up with the
  database and never rotate it casually**: values encrypted with a lost key are
  unrecoverable (channels and integrations then ask for their secrets again, users must
  re-enrol 2FA through an administrator reset).
- `POSTGRES_PASSWORD` — keep it URL-safe (hex), it is embedded in the DSN.

Both can be provided as files instead (`INFRADASH_SECRET_KEY_FILE=/run/secrets/…`), for
Docker secrets or Kubernetes.

> [!IMPORTANT]
> Session cookies carry the `Secure` attribute unless `INFRADASH_INSECURE_COOKIES=true`.
> Browsers drop `Secure` cookies on plain `http://` (except `localhost`), so sign-in seems
> to "do nothing" over plain HTTP. Use HTTPS ([§4](#4-tls-and-reverse-proxy)), or set the
> variable on a trusted LAN only.

## 3. First-run setup

Until an administrator exists, the server prints the setup URL and a one-time token at
every start:

```sh
docker compose logs infradash | grep -E "Open:|Setup token:"
```

Open the URL, paste the token, create the administrator. The token is regenerated on every
restart until setup completes; `INFRADASH_SETUP_TOKEN` (≥ 16 characters) fixes it, which is
handy for automated deployments (remove it afterwards). Setup attempts are rate limited
(5/min/IP) and the endpoint answers `409 setup_completed` once a user exists.

Then, in the UI:

1. **Profile → Two-factor authentication**: enable TOTP and store the recovery codes.
2. **Settings**: instance name, public URL (overrides `INFRADASH_PUBLIC_URL`), retention,
   session lifetime, *Require 2FA*, alert thresholds, total bandwidth capacity.
3. **Admin → Users**: create named accounts (`operator`/`viewer` or custom roles) rather than
   sharing the administrator.

## 4. TLS and reverse proxy

InfraDash can terminate TLS itself (`INFRADASH_TLS_CERT`/`INFRADASH_TLS_KEY`, reloaded
when the files change), but a reverse proxy is the usual setup.

**Caddy (automatic HTTPS)** — [`deploy/caddy/`](../deploy/caddy/):

```sh
# deploy/.env
INFRADASH_DOMAIN=dash.example.com
ACME_EMAIL=you@example.com
INFRADASH_PUBLIC_URL=https://dash.example.com
INFRADASH_TRUSTED_PROXIES=172.19.0.0/16   # your compose network subnet, see below

docker compose -f docker-compose.yml -f caddy/docker-compose.caddy.yml up -d
```

The override runs Caddy on 80/443 and stops publishing port 8080. DNS must point to the
host and ports 80/443 must be reachable for the ACME challenge.

**Nginx** — [`deploy/nginx/infradash.conf`](../deploy/nginx/infradash.conf): TLS, HTTP→HTTPS
redirect, WebSocket upgrade, `client_max_body_size 8m` (agent reports and topology layouts
can exceed Nginx's 1 MiB default).

**Any proxy** must:

- keep the `Host` header (InfraDash ignores `X-Forwarded-Host` on purpose);
- set `X-Forwarded-For` and `X-Forwarded-Proto`;
- upgrade WebSockets on `/api/v1/realtime/ws` (idle timeout > 30 s: the server pings every 30 s);
- allow request bodies of at least 4 MiB on `/api/agent/v1/report`.

**`INFRADASH_PUBLIC_URL`** is the URL users and agents use. It is baked into install
commands, `install.sh`, inbound webhook URLs and the setup link, and its origin is trusted
by the CSRF Origin check. Install commands are only generated for URLs made of shell-safe
characters.

**`INFRADASH_TRUSTED_PROXIES`** lists the CIDRs/IPs whose `X-Forwarded-*` headers are
believed. Set it to the proxy's address *as seen by InfraDash*:

| Setup | Value |
|---|---|
| Caddy override (same compose project) | the compose network subnet: `docker network inspect infradash_default -f '{{(index .IPAM.Config 0).Subnet}}'` |
| Nginx on the Docker host, published port | the bridge gateway of that network (e.g. `172.18.0.1`) |
| Binary + proxy on the same host | `127.0.0.1,::1` |

Without it, behind a proxy: every client shares the proxy's IP (rate limits, lockouts and
the anti-DDoS webhook limit apply to everyone at once; the audit log shows the proxy), and
`https` is not detected (no HSTS; the Origin check may reject browser requests whose
`Origin` is `https://…` while the server thinks it is served over `http` — the server logs
a hint when this happens). Never list networks that untrusted clients can send from.

## 5. Installing agents

Open **Agents → Add agent** in the UI, choose the target (new server, VM under a server,
existing asset; optionally a location), and copy the command:

```sh
(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s
(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s -- --premium   # full-screen TUI
```

The token reaches the installer on its input (`echo` is a shell builtin), never on a command
line: other users of the host cannot read it in the process list and sudo does not log it.
It stays in your shell history (tokens are single-use and expire). Flags go after `-s --`;
`--token ide_…` still works but exposes the token to local users.

What happens (both installers, idempotent):

1. Pre-flight: root, Linux, systemd, arch, connectivity (`/api/agent/v1/version`), clock skew.
2. Download `infradash-agent` from **your** server, verify its SHA-256 against
   `/api/agent/v1/download/checksums.txt`, install to `/usr/local/bin`.
3. Create the system user `infradash-agent` (no shell, no home).
4. Docker: ask before adding the user to the `docker` group (root-equivalent).
5. Enroll (the token is passed through the environment, never argv), write
   `/etc/infradash-agent/agent.yaml`. A failed `--reenroll` stops here, before the Proxmox
   token is touched.
6. Proxmox: create the read-only API token ([§6](#6-proxmox-ve)) and pin the node certificate.
7. Apply the Docker/Proxmox choices to `agent.yaml` (`infradash-agent configure`), secure it
   (`root:infradash-agent 0640`).
8. Install and start the hardened systemd unit, wait for the first report, print the
   dashboard link.

Re-running the command (an enrollment token is only needed with `--reenroll`) upgrades the
agent, keeps its enrollment, applies `--docker yes|no` / `--proxmox yes|no` to the running
agent (`auto` keeps an earlier "no"), re-creates a deleted Proxmox token and re-pins the node
certificate.

Useful flags: `--name`, `--docker yes|no`, `--proxmox yes|no|auto`, `--tls-fingerprint HEX`
(pin a self-signed server certificate), `--insecure-http` (plain HTTP server, LAN only),
`--reenroll`, `--yes`, `--uninstall [--purge-proxmox-token]`. Logs:
`/var/log/infradash-installer.log` (mode 0600, secrets never written).

On the host:

```sh
systemctl status infradash-agent
journalctl -u infradash-agent -f
sudo infradash-agent status                          # last report, last error
sudo infradash-agent check --config /etc/infradash-agent/agent.yaml   # collect once + connectivity
```

## 6. Proxmox VE

### Agent on each node (recommended)

The installer detects Proxmox (`/etc/pve` + `pveversion`) and runs:

```sh
pveum user add infradash@pve --comment "InfraDash agent (read-only)"
pveum aclmod / -user infradash@pve -role PVEAuditor
pveum user token add infradash@pve agent --privsep 0 --output-format json
```

The agent reads the **local** API (`https://127.0.0.1:8006`) pinned to the fingerprint of
the certificate `pveproxy` serves (`/etc/pve/local/pveproxy-ssl.pem` when a custom or ACME
certificate is installed, else `/etc/pve/local/pve-ssl.pem`), and only reports guests running
on its node. Install one agent per node of a cluster.

After replacing or renewing the node certificate (e.g. an ACME renewal), re-run the install
command on the node: it re-pins the new certificate without a new token. Until then the
agent's Proxmox collector fails with "the node certificate changed … re-run the installer"
(the agent cannot read `/etc/pve` to re-pin by itself).

### Agentless integration

**Integrations → Add → Proxmox VE**: base URL (`https://pve1.example.com:8006`), API token ID
and secret, `verify_tls` (default on) and an optional SHA-256 fingerprint. Turning
`verify_tls` off is only accepted together with a fingerprint: the integration never
connects without authenticating the server. Create the token like above
(`PVEAuditor` on `/`), on any node of the cluster. The sync interval (15 s – 24 h, default
60 s) is per integration.

Both modes use the same references (`pve:<cluster>:qemu:<vmid>`…), so running both never
creates duplicates; an agent enrolled on a node that the integration created is linked to
it. Two *standalone* hosts sharing a node name (e.g. both `pve`) collide; give nodes unique
names.

### Proxmox VE 8: guest IP addresses

Guest IPs are read from the QEMU guest agent (`qemu-guest-agent` must run in the VM) and
from LXC interfaces. On **Proxmox VE 8**, the guest-agent endpoint requires `VM.Monitor`,
which PVEAuditor lacks: VMs then show no IPs and in-guest agents link to their VM by
hostname only. `VM.Monitor` also grants access to the QEMU monitor, so it is **not**
read-only; grant it only if the IPs are worth it:

```sh
pveum role add InfraDashGuestAgent --privs VM.Monitor
pveum aclmod /vms -user infradash@pve -role InfraDashGuestAgent
```

On **Proxmox VE 9**, `VM.Monitor` is gone and guest-agent reads use `VM.GuestAgent.Audit`,
which PVEAuditor includes. Remove the custom role before upgrading to 9 (`pve8to9` flags it).

### ZFS pools on non-Proxmox hosts

The agent lists ZFS pools with `zpool list` when `/dev/zfs` is visible. The hardened unit
uses `PrivateDevices=true`, which hides `/dev/zfs`, so ZFS pools are **not** collected by
default (the collector reports itself unavailable, nothing breaks). Proxmox storages backed
by ZFS are still reported through the Proxmox API. To collect raw ZFS pools, see
[agent-protocol.md §7](agent-protocol.md#zfs-and-privatedevices).

## 7. ICMP monitors

ICMP monitors first try unprivileged ICMP sockets, which need the server's group inside
`net.ipv4.ping_group_range`, then raw sockets, which need `CAP_NET_RAW`. The compose file
sets the sysctl, which is all the non-root container needs (Docker usually sets it by
default as well). `cap_add: NET_RAW` only helps a container run as root: a non-root
process never gains it, especially with `no-new-privileges`. Elsewhere:

- systemd: `AmbientCapabilities=CAP_NET_RAW` (and `CapabilityBoundingSet=CAP_NET_RAW`), or
  `sysctl -w net.ipv4.ping_group_range="0 2147483647"` (persist in `/etc/sysctl.d/`);
- Kubernetes: `securityContext.sysctls` (`net.ipv4.ping_group_range` is a safe sysctl) or
  `capabilities.add: [NET_RAW]`.

Without either, ICMP checks fail with an explicit "ICMP not permitted" error; TCP and HTTP
monitors are unaffected.

<a id="backup-and-restore"></a>
## 8. Backup and restore

Back up **both** the database and `INFRADASH_SECRET_KEY` (keep the key separately from the
dumps, e.g. in a password manager).

```sh
cd deploy
# Backup (custom format, compressed)
docker compose exec -T postgres pg_dump -U infradash -d infradash -Fc > infradash-$(date +%F).dump

# Restore into the running stack (stop the server first)
docker compose stop infradash
docker compose exec -T postgres pg_restore -U infradash -d infradash --clean --if-exists < infradash-2026-01-31.dump
docker compose start infradash
```

A nightly cron job running the `pg_dump` line, plus off-site copies, is enough for most
installs. The volume can also be snapshotted while PostgreSQL is stopped. The bulk of the
database is metric history: lower *Raw metrics retention* and *Rollup retention* in
Settings to shrink it.

Restoring to a new host: restore the dump, reuse the same `INFRADASH_SECRET_KEY`, keep
`INFRADASH_PUBLIC_URL` (agents keep their server URL and credentials).

## 9. Upgrading

```sh
cd deploy
docker compose exec -T postgres pg_dump -U infradash -d infradash -Fc > pre-upgrade.dump
# pin the new version in .env: INFRADASH_IMAGE=ghcr.io/m4xyll/infradash:X.Y.Z
docker compose pull && docker compose up -d
docker compose logs -f infradash          # "migration applied", "InfraDash server started"
```

- Migrations run at start-up, in a transaction per file; there is no automatic
  downgrade: roll back by restoring the pre-upgrade dump with the previous image.
- The web UI checks GitHub for a newer stable release (read-only, from the browser, so
  it also works when the server itself cannot reach api.github.com) and shows a badge
  in the top bar plus a "Version" section in Settings.
- The image ships the agent binaries of the same version; re-run the install command on a
  host (it keeps the enrollment) to upgrade its agent. Older agents keep reporting while the
  protocol version is supported.
- PostgreSQL major upgrades (e.g. 17 → 18) need a dump/restore into a new volume.
- Read the [CHANGELOG](../CHANGELOG.md) first.

### In-app updates (optional)

With the `updater` sidecar enabled, Settings → Version grows an **Install** button:
one click pulls the released image, pins it in `deploy/.env` (`INFRADASH_IMAGE`),
rolls the `infradash` container and verifies the new version answers. No terminal
needed; the browser page reloads on its own when the new version is up.

Enable it by adding to `deploy/.env`:

```sh
# shared secret between the app and the sidecar
INFRADASH_UPDATER_TOKEN=<openssl rand -hex 32>
# where the app reaches the sidecar on the compose network
INFRADASH_UPDATER_URL=http://updater:8081
# namespace updates are installed from (the sidecar refuses anything else)
INFRADASH_UPDATE_IMAGE=ghcr.io/m4xyll/infradash
# start the sidecar
COMPOSE_PROFILES=updater
```

then `docker compose up -d` once (the sidecar image builds locally on first start,
or use the published `ghcr.io/m4xyll/infradash-updater:X.Y.Z` via
`INFRADASH_UPDATER_IMAGE`).

How it is scoped:

- The sidecar (`deploy/updater/`) is the **only** container with the Docker socket;
  the app image itself stays distroless, read-only and socket-less. It is a ~40 MB
  Alpine image running a small standard-library Go server.
- It accepts one request shape only: an image under `INFRADASH_UPDATE_IMAGE` with a
  strict semver tag (no `latest`, no arbitrary images), authenticated with the shared
  bearer token. One update at a time; each job's log is queryable by the UI.
- The app only forwards what you click: `POST /api/v1/updates/apply` requires the
  `settings:write` permission, refuses versions older than the running one (a
  reinstall of the same version needs an explicit `force`), and writes an audit
  entry (`server.update`).
- Rollback: put the previous version back in `deploy/.env` and
  `docker compose up -d` (see §9 for the database caveat — there is no automatic
  downgrade).

Without the sidecar the UI keeps the manual workflow above: it detects the release
and links to GitHub, and `POST /updates/apply` answers 409.

## 10. Running without Docker

```sh
make web build dist           # or download the release binaries + checksums.txt
sudo install -m 0755 bin/infradash-server /usr/local/bin/
sudo install -d -m 0755 /opt/infradash/dist && sudo cp dist/linux-* dist/checksums.txt /opt/infradash/dist/
sudo useradd --system --home-dir /nonexistent --shell /usr/sbin/nologin infradash
```

`/etc/infradash/server.env` (mode `0640`, `root:infradash`):

```sh
INFRADASH_DATABASE_URL=postgres://infradash:…@127.0.0.1:5432/infradash?sslmode=disable
INFRADASH_SECRET_KEY=…
INFRADASH_PUBLIC_URL=https://dash.example.com
INFRADASH_TRUSTED_PROXIES=127.0.0.1,::1
INFRADASH_LISTEN=127.0.0.1:8080
```

`/etc/systemd/system/infradash-server.service`:

```ini
[Unit]
Description=InfraDash server
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
User=infradash
Group=infradash
EnvironmentFile=/etc/infradash/server.env
ExecStart=/usr/local/bin/infradash-server
Restart=on-failure
# ICMP monitors: raw-socket fallback (see §7).
AmbientCapabilities=CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_RAW
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictNamespaces=true
LockPersonality=true
MemoryDenyWriteExecute=true
SystemCallArchitectures=native
UMask=0077

[Install]
WantedBy=multi-user.target
```

The release `checksums.txt` also lists the server binaries; the server only serves the
agent and installer files from `INFRADASH_DIST_DIR`.

## 11. The container image

| | |
|---|---|
| Base | `gcr.io/distroless/static-debian13:nonroot` (no shell, no package manager) |
| User | `nonroot` (65532:65532) |
| Files | `/infradash-server`; `/opt/infradash/dist/` with `linux-{amd64,arm64}-infradash-{agent,installer}` and `checksums.txt` |
| Port | 8080 (`INFRADASH_LISTEN`) |
| Health | `HEALTHCHECK` runs `/infradash-server --healthcheck` (probes `/healthz` locally, TLS-aware) |
| Platforms | `linux/amd64`, `linux/arm64` |
| Labels | OCI (`org.opencontainers.image.version`, `revision`, `source`…) |

Build it yourself: `make docker` (local platform) or `make docker-multi IMAGE=registry/infradash:tag PUSH=1`.
Health endpoints: `GET /healthz` (process alive), `GET /readyz` (database reachable, `503` otherwise).
