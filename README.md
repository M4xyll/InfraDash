<div align="center">

# InfraDash

**One self-hosted dashboard for your whole infrastructure, from homelab to hosting provider.**

Servers, VMs, containers, IP addresses, storage, backups, bandwidth, status monitoring,
a live topology map and anti-DDoS: one Go binary, one PostgreSQL database, and agents
that never open a port.

[Quick start](#quick-start) ·
[Features](#features) ·
[Agents](#installing-agents) ·
[Proxmox](#proxmox-ve) ·
[Configuration](#configuration) ·
[Docs](docs/) ·
[Security](SECURITY.md)

</div>

---

## Why InfraDash?

Most teams keep their infrastructure in five places: a spreadsheet of servers, an IPAM
tool, the hypervisor UI, an uptime checker and a graphing stack. InfraDash brings them
together in one inventory where everything is linked: the VM knows its host, its IPs,
its disks, its backups and its monitors, and the whole picture updates live.

- **Self-hosted and air-gap friendly.** A single static binary serves the API, the web
  UI and the background workers. No external CDN, no telemetry, no cloud account.
- **Agents are outbound-only.** The agent pushes over HTTPS and never listens, so
  hosts behind NAT or strict firewalls work and monitored hosts expose nothing new.
- **Security first.** Argon2id, TOTP 2FA, RBAC, scoped API tokens, CSRF protection,
  strict CSP, encrypted secrets at rest and a full audit log. See [docs/security.md](docs/security.md).
- **Works with or without agents.** Add servers by hand, monitor them by IP, or install
  the agent for live metrics and automatic discovery of VMs, containers and storage.

<!--
## Screenshots

TODO(maintainers): add screenshots once the UI is final. Suggested set:
dashboard (dark + light), topology map, asset detail, IPAM subnet grid,
bandwidth with p95, anti-DDoS, TV mode, agent install wizard.

<p align="center">
  <img src="docs/images/dashboard.png" alt="InfraDash dashboard" width="900">
</p>
-->

## Features

| Area | What you get |
|---|---|
| **Inventory** | Dedicated servers, VMs (VPS/VDS/LXC) and containers in one hierarchy, with locations (datacenter, homelab, office, cloud…), tags, specs, costs, custom attributes and a tree view. Discovered assets keep your notes, tags and locations. |
| **IPAM** | IPv4 and IPv6 subnets (nested, VLANs, gateways, DNS), addresses with status (assigned, reserved, DHCP, deprecated), a visual grid per subnet, free-address listing and concurrency-safe "next free IP" allocation. Agents fill in the addresses they see. |
| **Storage & backups** | Storage pools (ZFS, LVM, Ceph, NFS, PBS…) with usage and over-commit, allocations per VM, backup targets (PBS, Storage Box, S3, NFS…) with agent-measured capacity, backup jobs with a report endpoint for your scripts, threshold alerts. |
| **Bandwidth** | Live per-server and total throughput against your uplink capacity, history from 1 hour to 30 days, with average, max, **95th percentile** (5-minute buckets) and transferred volume. |
| **Status monitoring** | ICMP, TCP and HTTP(S) monitors (status codes, keyword, TLS check) by IP or hostname, plus agent heartbeats and hypervisor state. Assets are `up`, `down`, `degraded`, `unknown` or in `maintenance`, with uptime, latency and a full status history. |
| **Notifications** | Webhooks (HMAC-signed), Discord, Slack and Telegram for asset/monitor/agent changes, DDoS attacks, storage thresholds and failed backups, with burst grouping. |
| **Topology** | An interactive map: internet → locations → servers → VMs → containers, plus storage and backup links, with live traffic on uplinks, automatic layout (ELK) and saved layouts. |
| **TV mode** | A full-screen wall display (`/tv`) for a NOC screen: problems first, live bandwidth, DDoS banner, optional outage chime (`?sound=1`), authenticated with a read-only kiosk token. |
| **Anti-DDoS** | Attack timeline, active attacks and protected IPs from **OVHcloud** (API), any **generic HTTP** JSON API (field mapping), or an inbound **signed webhook**. |
| **Access management** | Users, roles (admin, operator, viewer + custom) built from fine-grained permissions, **TOTP 2FA** (optionally mandatory) with recovery codes, session management, **API tokens** scoped to a subset of your permissions, **kiosk tokens**, and an **audit log** of every change and sign-in. |
| **Proxmox VE** | Hybrid: the agent on a node reads its local API with a read-only token, or the server polls a cluster remotely (agentless). Both create the same assets, never duplicates. |
| **Agents & installers** | A static Go agent (amd64/arm64) collecting host metrics, interfaces, filesystems, Docker containers, Proxmox guests and ZFS pools. Installed with a one-line script or a polished full-screen installer, both verifying SHA-256 checksums. |
| **UI** | React SPA, dark and light themes, English and French, keyboard command palette, global search, realtime updates over WebSocket, responsive down to phones. |

## Quick start

Requirements: Docker with the Compose plugin, `openssl`. From a clone of this repository:

```sh
cd deploy && cp .env.example .env && chmod 600 .env
sed -i -e "s|^INFRADASH_SECRET_KEY=.*|INFRADASH_SECRET_KEY=$(openssl rand -base64 32)|" \
       -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 32)|" .env
docker compose up -d
```

Then open `http://<host>:8080/setup` (the exact link is in the logs, next to the setup token).

> [!IMPORTANT]
> Session cookies are `Secure` by default, so browsers only sign you in over **HTTPS**
> (or `http://localhost`). Put InfraDash behind a TLS reverse proxy ([Caddy example](deploy/caddy/),
> automatic certificates), or, on a trusted LAN only, set `INFRADASH_INSECURE_COOKIES=true`.
> Also set `INFRADASH_PUBLIC_URL` to the address users and agents will use.

No published image yet? `docker compose up -d --build` builds it from source
(multi-stage `Dockerfile`, a few minutes).

The full guide, including TLS, upgrades and hardening, is in [docs/deployment.md](docs/deployment.md).

### First-run setup token

A fresh instance can only be claimed by someone who can read its logs. Until the first
administrator exists, the server prints a one-time **setup token** at every start:

```sh
docker compose logs infradash | grep -A1 "Open:"
#     Open:         https://dash.example.com/setup
#     Setup token:  3Hk…
```

Paste it on `/setup` with your administrator account details. The token changes on every
restart until setup is done (set `INFRADASH_SETUP_TOKEN` to choose it yourself). After setup,
enable 2FA on your profile, and consider making it mandatory in **Settings → Security**.

## Installing agents

In the UI, open **Agents → Add agent**: choose what the token enrolls (a new server, a
VM under a server, or an existing asset), and copy the command. Tokens are single-use
and expire after 24 hours by default.

**Simple installer** (bash, needs `curl` or `wget`, `sha256sum`, systemd):

```sh
(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s
```

**Premium installer** (animated full-screen TUI, same steps, same flags):

```sh
(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s -- --premium
```

The token reaches the installer through its input (`echo` is a shell builtin), never on a
command line: other users of the host cannot read it in the process list and sudo does not
log it. It does stay in your shell history, so keep tokens single-use and short-lived.
Flags go after `-s --`; `curl -fsSL https://dash.example.com/install.sh | sudo bash -s` alone
asks for the token. `--token ide_…` still works but exposes the token to local users.

Both are idempotent: re-running upgrades the agent, keeps its enrollment and applies the
`--docker`/`--proxmox` choices to the running agent. They download the agent from *your*
server, verify its SHA-256 checksum, create an unprivileged `infradash-agent` user, write a
hardened systemd unit and wait for the first report. On Proxmox VE nodes, re-run the
installer after replacing or renewing the node certificate (e.g. ACME): it pins the
certificate `pveproxy` serves (no new token needed).

| Flag | Meaning |
|---|---|
| `--docker yes\|no` | Grant Docker access (membership of the `docker` group is root-equivalent: you are asked by default) |
| `--proxmox yes\|no\|auto` | Proxmox VE integration (auto-detected) |
| `--name NAME` | Asset name (default: hostname) |
| `--tls-fingerprint HEX` | Pin the server's certificate (self-signed setups) |
| `--insecure-http` | Allow a plain `http://` server (LAN only) |
| `--reenroll` | Replace an existing enrollment |
| `--uninstall [--purge-proxmox-token]` | Remove the agent, its configuration and user |
| `--yes` | Non-interactive |

Agents send live metrics every 10 s (configurable per agent from the UI) and a full
inventory every 5 minutes or on change. Details: [docs/agent-protocol.md](docs/agent-protocol.md).

## Proxmox VE

InfraDash supports Proxmox two ways, and you can mix them: both use the same client and
the same identifiers, so a node or VM is never imported twice.

- **Agent on each node (recommended).** The installer detects Proxmox and creates a
  dedicated **read-only** API token (`infradash@pve!agent`, role **PVEAuditor**) with `pveum`.
  The agent queries the *local* API (`https://127.0.0.1:8006`), pinned to the node's own
  certificate, so the Proxmox API never has to be reachable from the dashboard.
  You get VMs, LXC containers, storages, disks, live guest metrics, and ZFS pools.
- **Agentless integration.** In **Integrations → Add → Proxmox VE**, give the cluster URL, a
  read-only API token and (for self-signed certificates) the certificate's SHA-256
  fingerprint. The server polls the cluster (every 60 s by default). TLS verification can
  only be disabled together with a fingerprint pin.
- **Agents inside VMs** add in-guest data (filesystems, Docker containers). An in-guest agent
  is linked to the VM discovered through Proxmox automatically (MAC address, then
  hostname); an agent enrolled on a node created by the agentless integration is linked to
  that node.

> [!NOTE]
> **Guest IP addresses** come from the QEMU guest agent (or LXC interfaces), so install and
> enable `qemu-guest-agent` in your VMs. On **Proxmox VE 9** the read-only
> `VM.GuestAgent.Audit` privilege, part of PVEAuditor, covers it. On **Proxmox VE 8**,
> guest-agent reads need `VM.Monitor`, which **PVEAuditor does not include**: VMs are
> listed without IPs unless you grant it, knowing that `VM.Monitor` also opens the QEMU
> monitor and is therefore not read-only. See [docs/deployment.md](docs/deployment.md#proxmox-ve-8-guest-ip-addresses).
> Without guest IPs, VM-to-agent linking falls back to the hostname.

## Configuration

Everything is configured through environment variables. Each also accepts `<NAME>_FILE`
pointing to a file (Docker/Kubernetes secrets).

| Variable | Default | Description |
|---|---|---|
| `INFRADASH_DATABASE_URL` | *(required)* | PostgreSQL DSN, e.g. `postgres://infradash:…@postgres:5432/infradash?sslmode=disable` |
| `INFRADASH_SECRET_KEY` | *(required)* | Base64 of 32 random bytes (`openssl rand -base64 32`). Encrypts stored secrets. **Back it up; never change it.** |
| `INFRADASH_PUBLIC_URL` | empty | External URL (install commands, webhook URLs, Origin check, setup link). Can be overridden in Settings. |
| `INFRADASH_LISTEN` | `:8080` | Listen address |
| `INFRADASH_TRUSTED_PROXIES` | empty | Comma-separated CIDRs/IPs of reverse proxies allowed to set `X-Forwarded-For`/`-Proto` |
| `INFRADASH_INSECURE_COOKIES` | `false` | Allow non-`Secure` cookies (plain-HTTP LAN or dev only) |
| `INFRADASH_TLS_CERT` / `INFRADASH_TLS_KEY` | empty | Built-in TLS (reloaded automatically when the files change) |
| `INFRADASH_SETUP_TOKEN` | random, logged | First-run setup token (≥ 16 characters) |
| `INFRADASH_DIST_DIR` | `/opt/infradash/dist` | Agent/installer binaries served to hosts (the image ships them) |
| `INFRADASH_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `INFRADASH_LOG_FORMAT` | `json` | `json` or `text` |
| `INFRADASH_DEV` | `false` | Development mode (CORS for the Vite dev server, text logs) |

Runtime settings (instance name, public URL, retention, session lifetime, mandatory 2FA,
alert thresholds, total bandwidth capacity) live in **Settings** in the UI.

## Reverse proxy

InfraDash should sit behind a TLS-terminating reverse proxy. Ready-made examples:

- [`deploy/caddy/`](deploy/caddy/): Caddy with automatic HTTPS, as a compose override
  (`docker compose -f docker-compose.yml -f caddy/docker-compose.caddy.yml up -d`).
- [`deploy/nginx/infradash.conf`](deploy/nginx/infradash.conf): Nginx with WebSocket upgrade.

Two settings matter: `INFRADASH_PUBLIC_URL=https://dash.example.com`, and
`INFRADASH_TRUSTED_PROXIES` set to the proxy's address as InfraDash sees it, so client IPs
(rate limits, audit log) and `https` (HSTS, cookies) are detected. The proxy must keep the
`Host` header and allow WebSocket upgrades on `/api/v1/realtime/ws`.

## Backing up InfraDash

Two things to back up, together:

1. **The database**:
   ```sh
   docker compose exec -T postgres pg_dump -U infradash -d infradash -Fc > infradash-$(date +%F).dump
   ```
   Restore into an empty database with `pg_restore --clean --if-exists -U infradash -d infradash`.
2. **`INFRADASH_SECRET_KEY`** (your `deploy/.env`). Without it, the integration credentials,
   notification webhooks and TOTP seeds in the dump cannot be decrypted.

Metrics history is the bulk of the database; retention is configurable in Settings.
See [docs/deployment.md](docs/deployment.md#backup-and-restore).

## Upgrading

```sh
cd deploy
docker compose exec -T postgres pg_dump -U infradash -d infradash -Fc > pre-upgrade.dump
docker compose pull && docker compose up -d     # or: git pull && docker compose up -d --build
```

Database migrations run automatically at start-up. Agents keep working across server
upgrades (the protocol is versioned); re-run the install command on a host to upgrade its
agent. Read the [CHANGELOG](CHANGELOG.md) before upgrading.

## Development

Requirements: Go 1.27, Node 26 with pnpm 12, Docker (for PostgreSQL).

```sh
make dev-server    # PostgreSQL container + Go server on :8080 (dev mode)
make dev-web       # Vite dev server on :5173 with hot reload (proxies the API)
make lint test     # gofmt, go vet, ESLint, tsc, Prettier; unit tests
make test-db       # every Go test with -race against a throwaway PostgreSQL
make web build     # production SPA embedded into bin/infradash-server
make dist          # static agent + installer for linux amd64/arm64 + checksums.txt
make docker        # container image
```

`make help` lists every target. Read [CONTRIBUTING.md](CONTRIBUTING.md) and
[docs/development.md](docs/development.md) before opening a pull request.

## Architecture

```mermaid
flowchart LR
    subgraph clients [Users]
        B[Browser / TV kiosk]
    end
    subgraph server [infradash-server · single Go binary]
        SPA[Embedded React SPA]
        API[REST API /api/v1<br/>+ WebSocket]
        W[Workers: status engine, monitors,<br/>rollups, Proxmox and DDoS sync,<br/>notifications]
    end
    DB[(PostgreSQL)]
    subgraph hosts [Monitored hosts]
        A1[infradash-agent<br/>server / Proxmox node]
        A2[infradash-agent<br/>inside a VM]
    end
    PVE[Proxmox VE API]
    EXT[OVHcloud API · HTTP APIs<br/>webhooks]
    N[Discord · Slack · Telegram · webhooks]

    B -- HTTPS --> SPA & API
    API <--> DB
    W <--> DB
    A1 -- HTTPS push only --> API
    A2 -- HTTPS push only --> API
    A1 -. local API, read-only token .-> PVE
    W -. agentless polling .-> PVE
    W -. polling / inbound webhook .-> EXT
    W --> N
    W -. ICMP / TCP / HTTP checks .-> hosts
```

| Component | Path | Role |
|---|---|---|
| `infradash-server` | `cmd/infradash-server`, `internal/server` | API, embedded SPA, workers (modules: inventory, IPAM, storage, telemetry, monitoring, notifications, integrations, ddos, views) |
| `infradash-agent` | `cmd/infradash-agent`, `internal/agent` | Collectors (host, network, filesystems, Docker, Proxmox, ZFS) and HTTPS transport |
| `infradash-installer` | `cmd/infradash-installer`, `internal/installer` | Premium TUI installer (Bubble Tea) |
| `install.sh` | `deploy/install.sh` | One-line installer, served by the server at `/install.sh` |
| Web UI | `web/` | React 19, TypeScript, Vite, Tailwind CSS, TanStack Query, React Flow + ELK |

Design documents: [architecture](docs/architecture.md) · [REST API](docs/api.md) ·
[agent protocol](docs/agent-protocol.md) · [security](docs/security.md) ·
[deployment](docs/deployment.md) · [troubleshooting](docs/troubleshooting.md).

## Roadmap ideas

Not commitments, just directions under consideration:

- Per-interface live rates and per-VM bandwidth history in realtime
- Monitor sorting server-side, bulk actions, CSV import/export of inventory and IPAM
- More anti-DDoS providers and hypervisors (e.g. libvirt/KVM, VMware), Kubernetes discovery
- More notification channels (e-mail, Matrix, ntfy, Gotify) and per-channel quiet hours
- OIDC single sign-on, WebAuthn/passkeys as second factor
- Machine-readable error codes in API errors, a public OpenAPI description
- A global token list and bulk session revocation for administrators
- Prometheus metrics endpoint for InfraDash itself

## Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md).
Security problems: please follow [SECURITY.md](SECURITY.md) and do not open a public issue.

## License

License: to be chosen by the project owner. Until a license file is added, no license is granted.
