# Troubleshooting

Start with the logs: `docker compose logs -f infradash` on the server (JSON lines; every
request has a `request_id`, also returned in the `X-Request-ID` header), and
`journalctl -u infradash-agent -f` plus `sudo infradash-agent status` on agent hosts.
Installer runs are logged to `/var/log/infradash-installer.log`.

## Server

### The server exits with "invalid configuration"

Every problem is listed at once, for example `INFRADASH_SECRET_KEY must decode to 32 bytes`.
Generate the key with `openssl rand -base64 32` (not `-hex`), and check that `*_FILE`
variables point to readable files.

### "waiting for database" then "database not reachable"

The server waits up to 60 s for PostgreSQL. Check `docker compose ps` (postgres must be
`healthy`), the password in `.env` (it is part of the DSN: use URL-safe characters), and,
outside compose, `sslmode` in `INFRADASH_DATABASE_URL`.

If you changed `POSTGRES_PASSWORD` after the first start, PostgreSQL still has the old one
(it is only applied when the volume is created): change it in the database
(`ALTER USER infradash PASSWORD '…'`) or restore the old value.

### I lost the setup token

It is printed again at every start until setup is completed:
`docker compose restart infradash && docker compose logs infradash | grep "Setup token"`.
Or set `INFRADASH_SETUP_TOKEN` (≥ 16 characters) and restart.

### Signing in does nothing / I am sent back to the login page

The session cookie is `Secure`: browsers drop it over plain `http://` (except
`localhost`). Use HTTPS, or set `INFRADASH_INSECURE_COOKIES=true` on a trusted LAN.

### "Cross-origin request blocked" (403) on every change behind a proxy

The browser sends `Origin: https://…` but InfraDash believes it is served over `http`,
because the proxy is not trusted. The server logs `request blocked: its Origin differs
from the server URL only by scheme` (once). Set `INFRADASH_TRUSTED_PROXIES` to the proxy's
address as InfraDash sees it ([deployment.md §4](deployment.md#4-tls-and-reverse-proxy)),
and `INFRADASH_PUBLIC_URL` to the HTTPS URL.

### All users get rate limited / the audit log shows the proxy IP

Same cause: without `INFRADASH_TRUSTED_PROXIES`, every request comes from the proxy's IP,
so per-IP limits (login 10/min, setup 5/min, enrollment 10/min, DDoS webhook 60/min) are
shared by everyone.

### Live updates do not arrive (the UI shows "Reconnecting")

The WebSocket `/api/v1/realtime/ws` is blocked by the proxy. Nginx needs the `Upgrade` and
`Connection` headers and a read timeout above 30 s ([example](../deploy/nginx/infradash.conf));
Caddy handles it automatically. Pages keep refreshing by polling meanwhile.

### 413 "Request body is too large"

The API accepts 1 MiB bodies (topology layouts 2 MiB, agent reports 4 MiB after
decompression). A proxy limit can be lower: Nginx's default is 1 MiB (`client_max_body_size`).

### `install.sh` returns 500 / enrollment tokens return 409

The server could not determine a shell-safe public URL to embed in the script or the
install command. Set `INFRADASH_PUBLIC_URL` (or **Settings → Public URL**) to a plain URL
such as `https://dash.example.com`.

### Agent downloads return 404 / install-info lists no binaries

The server serves agents from `INFRADASH_DIST_DIR` (`/opt/infradash/dist` in the image,
`dist/` with `make dev-server`). Outside the image, run `make dist` and copy the files
*and* `checksums.txt`; binaries missing from `checksums.txt` are not offered.

### Stored secrets "disappeared" (integrations or channels ask for credentials again)

`INFRADASH_SECRET_KEY` changed: secrets sealed with the previous key cannot be decrypted,
so they are skipped and reported as missing. Restore the previous key, or re-enter the
secrets. Users with 2FA sign in with a recovery code (those are hashed, not encrypted) or
get their 2FA reset by an administrator.

## Monitoring

### ICMP monitors fail with "ICMP not permitted"

The server may neither open unprivileged ICMP sockets nor raw sockets. In compose both are
configured; elsewhere add `CAP_NET_RAW` or include the server's GID in
`net.ipv4.ping_group_range` ([deployment.md §7](deployment.md#7-icmp-monitors)).

### A monitor target is rejected

Link-local (`169.254.0.0/16`, `fe80::/10`), multicast, unspecified and cloud-metadata
addresses (`169.254.169.254`, `fd00:ec2::254`, …) are refused by design. Internationalised domain
names must be entered in punycode (`xn--…`).

### An asset stays `unknown`

It has no signal: no active agent, no enabled monitor, and no hypervisor state. Add a
monitor or an agent. `maintenance` overrides every signal.

## Agents

### The installer stops at "Pre-flight checks"

- *not reachable*: the host cannot reach the server URL (DNS, firewall, proxy). Test
  `curl -v https://dash.example.com/api/agent/v1/version`.
- *plain HTTP*: the server URL is `http://`; pass `--insecure-http` (trusted networks only).
- *clock skew*: a warning only; fix NTP (`timedatectl`), TLS and token expiry depend on it.
- *systemd not found*: the installers need systemd; run `infradash-agent run` under your
  own supervisor instead.

### "checksum mismatch"

The downloaded binary does not match the server's `checksums.txt`: an intercepting proxy,
a truncated download, or a `dist` directory updated without its checksums. The installer
aborts on purpose; fix the cause and re-run.

### Enrollment fails with `invalid_token`

The token is unknown, revoked, expired or already used (all give the same answer on
purpose). Create a new one. A `409 conflict` means the target asset already has an active
agent: revoke it first, or use `--reenroll` on the host.

### The agent runs but the asset shows `down` / offline

`sudo infradash-agent status` shows the last error:

- `unauthorized`: the agent was revoked or deleted in the UI. It retries every 5 minutes;
  re-enroll with a new token and `--reenroll`.
- TLS errors: the server certificate changed while pinned (`--tls-fingerprint`); re-run
  the installer with the new fingerprint, or `--reenroll`.
- `rate_limited`: the agent honours `Retry-After`; check for duplicated agents with the
  same config.

An agent counts as offline after 3 missed report intervals (+5 s).

### Containers are missing

Docker access was not granted (`--docker no`, or the prompt was declined). Re-run the
installer with `--docker yes`; the agent user joins the `docker` group (root-equivalent).

### VMs have no IP addresses

The QEMU guest agent must run inside the VM, and on Proxmox VE 8 the token needs
`VM.Monitor` ([deployment.md](deployment.md#proxmox-ve-8-guest-ip-addresses)). Stopped VMs
and timeouts keep the previously known addresses.

### ZFS pools are missing on a non-Proxmox host

The hardened unit hides `/dev/zfs` (`PrivateDevices=true`), so the ZFS collector reports
itself unavailable. See [agent-protocol.md §7](agent-protocol.md#zfs-and-privatedevices).

### The same Proxmox node appears twice

Two standalone nodes with the same name (e.g. two hosts called `pve`) produce the same
identifiers and collide; give every node a unique name. A node created by the agentless
integration and then enrolled with an agent token is linked automatically when its name
or hostname matches exactly one node.

## Getting help

Open an issue with the version (`infradash-server --version`), the deployment method and
the relevant log lines, **after removing tokens, passwords and keys**. Security issues:
see [SECURITY.md](../SECURITY.md).
