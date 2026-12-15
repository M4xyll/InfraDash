# Demo dataset (`infradash-seed`)

`infradash-seed` fills an InfraDash instance with a large, coherent, fictional
infrastructure — for demos, screenshots, UI work and load testing — and can keep it
moving in real time. It goes through the **public API** (so a run is also an end-to-end
exercise of the API and of the agent protocol); only the history no API accepts is
written straight into PostgreSQL.

Use it on a **demo or development instance only**: it creates users, agents, an
integration and a default topology layout, and `--reset` deletes anything named like a
demo entity.

## Quick start

```bash
go build -o bin/infradash-seed ./cmd/infradash-seed

# Fresh instance: the seeder runs the first-run setup with the setup token.
export INFRADASH_SEED_PASSWORD='a-long-admin-password'          # admin account (created or existing)
export INFRADASH_SETUP_TOKEN='…'                                 # only for a fresh instance
export INFRADASH_SEED_DATABASE_URL='postgres://…/infradash'      # optional: 30 days of history
bin/infradash-seed --server http://127.0.0.1:8080 --size medium --live
```

Plain `http://` is accepted for loopback servers only (`--insecure-http` otherwise): the
seeder sends a password. Prefer the environment variables over `--password` /
`--database-url` flags, which show up in the process list.

| Flag | Default | Meaning |
|---|---|---|
| `--server` | `$INFRADASH_SEED_SERVER` or `http://127.0.0.1:8080` | server base URL |
| `--login` / `--password` | `admin` / `$INFRADASH_SEED_PASSWORD` | administrator account (no 2FA) |
| `--setup-token` | `$INFRADASH_SETUP_TOKEN` | completes the setup of a fresh instance |
| `--database-url` | `$INFRADASH_SEED_DATABASE_URL` | enables the history backfill |
| `--size` | `medium` | `small`, `medium` or `large` |
| `--seed` | `42` | same seed → same dataset (names, IPs, MACs, curves) |
| `--state` | `infradash-seed-state.json` | agent tokens, webhook secret, demo users' password (mode 0600, keep it private) |
| `--users-password` | random | password of the demo operator/viewer accounts |
| `--reset --yes` | | delete the demo data, then seed again (`--no-seed` to only delete) |
| `--live` | | animate the instance (see below); `--interval 10s`, `--duration 0` (until Ctrl-C), `--no-simulators` |
| `--backfill` | | rewrite the history of an already seeded instance (idempotent) |

An instance that already holds the dataset is not seeded twice: run `--live` to animate
it, `--backfill` to rewrite its history or `--reset --yes` to start over. The state file
remembers the seed, size and seeding time, so `--live` continues the same curves.

## What is created

The *medium* dataset (default) — *small* is a subset, *large* adds ten Proxmox nodes and
~130 more guests:

* **3 locations**: Paris DC (hosting provider), Frankfurt Colo (colocation), Home Lab.
* **12 servers**: a 3-node Proxmox cluster and an edge server in Paris, a PBS backup
  server, a standalone Proxmox node, two KVM hosts selling VPS/VDS and a database server
  in Frankfurt, a home Proxmox node, a NAS and a Raspberry Pi whose agent went silent
  two days ago.
* **~46 VMs** (VM/LXC discovered from the Proxmox inventories, customer VPS/VDS declared
  by hand, some with their own agent, two stopped, one in maintenance) and **~60 Docker
  containers** (web stacks, mailcow, Gitea, monitoring, MinIO, Immich, Home Assistant…).
* **IPAM**: public /24 and /27, /29 failover blocks routed to servers, IPv6 /64s,
  private /24s with VLANs; ~160 addresses (assigned, reserved with expiry, DHCP, VIPs,
  a MetalLB range) — both declared and discovered by the agents; VPS addresses taken
  with the *allocate next free* endpoint.
* **Storage**: Proxmox-like pools (`local`, `local-lvm`, ZFS `tank`, shared Ceph and
  NFS, PBS datastore) with allocations matching the guests' disks, one pool near full.
* **Backups**: PBS (capacity read by its agent), a storage box and an S3 bucket;
  21 jobs, some failed or in warning, one running, one never run.
* **26 monitors** (ICMP, TCP, HTTP/HTTPS) with 7 days of results: realistic latency,
  a shared incident in Paris, a VPS unreachable for a day, an SMTP service down for
  three hours, two flapping services.
* **Metrics**: 30 days of 5-minute rollups and 6 hours of raw samples per server, VM and
  container — daily curves, weekends, noise, a marketing-campaign spike and the traffic
  of past attacks; uplink capacities of 1 and 10 Gbps.
* **Anti-DDoS**: a `ddos_webhook` integration fed through its signed endpoint with
  ~20 attacks over 30 days and one active attack.
* **Access**: users `camille` (operator) and `noah` (viewer), a kiosk token (URL in the
  state file), and a saved default topology layout.

All addresses come from documentation ranges (RFC 5737, RFC 3849) and RFC 1918; names
use the `acme.example` zone and fictional providers.

## History backfill

With `--database-url`, the seeder writes what the API cannot backdate: metric rollups
and raw samples, monitor results, status events, the last contact of the silent agent,
creation dates, and the current monitor/asset states they lead to (so the status engine
has nothing to "discover" at seeding time). Rows are inserted with
`ON CONFLICT DO NOTHING`; the seeded subjects' events before the seeding time are
replaced, so `--backfill` can be run again. Without a database URL the instance only
has data from the seeding time on.

## Live mode

`--live` keeps the instance alive, e.g. for screenshots:

* every agent of the plan (except the silent one) reports every 10 s through the real
  agent API, with a full inventory every 5 minutes — CPU, memory, bandwidth, guests and
  containers continue the backfilled curves;
* the services checked by the TCP/HTTP monitors are simulated on **loopback mirror
  addresses** (`127.b.c.d` for an asset address `a.b.c.d`; HTTPS with an in-memory
  self-signed certificate), two of them flapping on a schedule. The server performs its
  checks for real, so it must run **on the same host** (or network namespace) as the
  seeder; otherwise those monitors go down;
* the anti-DDoS provider keeps notifying: the active attack grows, a short attack starts
  and ends about every 40 minutes, and the attacked server's inbound traffic rises.

Without `--live`, the dataset decays like a fleet that lost power: agents are offline
after ~35 s and the TCP/HTTP monitors fail. Run `--live` again to bring it back.

## Notes

* Enrollment is rate-limited to 10 per minute per IP: a *medium* run waits about a
  minute and a half, *large* (~70 agents) about six minutes.
* Agent tokens are stored in the state file; if they are revoked in the UI, `--live`
  enrolls the agent again.
* The ICMP monitors target the loopback mirrors as well, so they need ICMP to be allowed
  for the server (see `deployment.md` §7); the "unreachable" VPS pings a documentation
  address on purpose.
