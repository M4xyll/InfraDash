# Security

InfraDash holds a map of your infrastructure, credentials for hypervisor and DDoS
provider APIs, and agents on many hosts. This document describes what it protects, the
controls in place, the residual risks we accept, and how to harden a deployment.
Vulnerability reporting: [SECURITY.md](../SECURITY.md). Control reference table:
[architecture.md §4](architecture.md#4-security-model).

- [Assets and trust boundaries](#assets-and-trust-boundaries)
- [Threat model](#threat-model)
- [Controls](#controls)
- [Accepted risks and limitations](#accepted-risks-and-limitations)
- [Hardening checklist](#hardening-checklist)

## Assets and trust boundaries

| Asset | Where | Why it matters |
|---|---|---|
| Inventory, IPAM, topology | PostgreSQL | Reconnaissance value: what runs where, which IPs, which uplinks |
| Integration credentials (Proxmox tokens, OVH keys, HTTP headers, webhook signing secrets) | `integrations.secrets`, AES-256-GCM | Access to third-party APIs |
| Notification secrets (webhook URLs, bot tokens) | `notification_channels.secrets`, AES-256-GCM | Posting in chat channels |
| TOTP seeds | `users`, AES-256-GCM | Second factor |
| Passwords | `users.password_hash`, argon2id | Account takeover |
| Sessions, API, kiosk, enrollment and agent tokens | SHA-256 hashes only | Impersonation |
| `INFRADASH_SECRET_KEY` | Server environment | Decrypts every stored secret |
| Agent hosts | Monitored servers | An agent runs on each of them |

```
 Internet / LAN ──HTTPS──▶ reverse proxy ──▶ infradash-server ──▶ PostgreSQL (private network)
   browsers, TV, API clients                 │        ▲
                                             │        └── agents (outbound HTTPS only, bearer ida_…)
                                             ├──▶ Proxmox API, OVH API, generic HTTP (outbound, pinned/validated)
                                             ├──▶ notification endpoints (outbound)
                                             └──▶ monitor targets (ICMP / TCP / HTTP)
 Anti-DDoS provider ──HTTPS (signed)──▶ /api/hooks/ddos/{id}
```

Trust boundaries: the browser (untrusted input, cookie-authenticated), API clients (bearer
tokens), agents (each authenticated, but a compromised host is untrusted), inbound webhooks
(HMAC-authenticated), third-party APIs (responses treated as untrusted data), and the
monitored network (monitor responses are untrusted).

## Threat model

| # | Threat | Main controls |
|---|---|---|
| T1 | Claiming a fresh, publicly reachable instance | One-time setup token printed only in server logs; setup closes once a user exists; 5/min/IP |
| T2 | Credential stuffing and brute force | argon2id, 10/min/IP on login, progressive account lockout (5 failures → 15 min, doubling up to 24 h), generic error messages, TOTP 2FA (optionally mandatory) |
| T3 | Session theft | `HttpOnly`, `Secure`, `SameSite=Lax` cookie; 32-byte random token stored hashed; idle and absolute expiry; rotation on login and after 2FA; per-session revocation; password change revokes other sessions |
| T4 | CSRF and cross-site WebSocket hijacking | Synchronizer token (`X-CSRF-Token`) on every unsafe cookie-authenticated request, public routes included; `Origin` / `Sec-Fetch-Site` check; WebSocket opened with a one-time 30 s ticket obtained by an authenticated POST, `Origin` validated |
| T5 | XSS, clickjacking | React escaping, strict CSP (`script-src 'self'`, no inline scripts, no third-party origins), `frame-ancestors 'none'`, `X-Frame-Options: DENY`, `nosniff` |
| T6 | Privilege escalation inside the app | RBAC with per-route permissions; API tokens limited to a subset of the creator's permissions; `users:write` holders cannot grant, or act on accounts holding, permissions they lack; last-administrator guard; credential-changing and token-creating routes require an interactive session (not an API token) |
| T7 | Leaking stored secrets | AES-256-GCM with a per-row AAD (a ciphertext cannot be moved to another row); secrets never returned by the API (only `secret_fields_set`), never logged, never written to audit metadata; error messages never echo secret values; changing an integration's destination (any URL field) requires its stored secrets to be entered again, so they cannot be redirected to another host |
| T8 | SSRF through monitors, webhooks, integrations | Cloud-metadata and link-local addresses refused (checked after DNS resolution and on every connection); response size limits and timeouts; proxies ignored so destination checks see the real address; response bodies never returned to the user |
| T9 | Malicious or compromised agent | Per-agent secret (`ida_…`, revocable); 4 MiB decompressed limit (zip-bomb safe); list size limits; per-agent rate limit; an agent only writes data for its own asset and its own children: container and ZFS references are namespaced with its asset id, Proxmox guests and storages are only accepted within the node identity its server asset is bound to (same cluster; node-local storages of its own node; an in-guest agent is never a node; `collect_proxmox=false` enforced server-side), and an address held by another attended asset never moves to it; strings sanitised; labels of containers never collected (they often hold secrets) |
| T10 | Tampered agent binaries | Installers download from the operator's own server and verify SHA-256 against `checksums.txt`; optional certificate pinning (`--tls-fingerprint`); release images carry build provenance |
| T11 | Compromise of a monitored host through the agent | The agent listens on no port; runs as an unprivileged user under a hardened systemd unit (no capabilities, `ProtectSystem=strict`, `NoNewPrivileges`, `MemoryDenyWriteExecute`…); config readable but not writable by the agent; Docker access is opt-in with an explicit root-equivalence warning; the Proxmox token is read-only (PVEAuditor) |
| T12 | Forged anti-DDoS events | Per-integration HMAC-SHA256 over `timestamp.body` with ±300 s window, constant-time comparison, 256 KiB / 500-event limit, per-IP rate limit, unknown integrations answer 404 |
| T13 | Abuse of public endpoints (DoS) | Per-IP limits on setup, login, 2FA, enrollment and webhooks; request body limits (1 MiB API); 30 s API timeout; WebSocket connection caps (1000 total, 20 per user), bounded per-client queues, client message rate limit |
| T14 | Spoofed client IP | `X-Forwarded-*` honoured only from `INFRADASH_TRUSTED_PROXIES`, walked right-to-left; `X-Forwarded-Host` never honoured |
| T15 | Repudiation | Append-only audit log of every mutation, sign-in (success and failure), token creation, enrollment and webhook ingestion, with actor, IP and outcome |

## Controls

### Authentication

- Passwords: argon2id (64 MiB, t=3, p=2, 16-byte salt), 12–256 characters, not equal to
  username or e-mail. Changing it revokes other sessions.
- TOTP (RFC 6238) with replay protection and 10 single-use recovery codes (hashed). Admins can
  require 2FA for everyone (`security.require_2fa`): users without TOTP can then only reach
  their profile until they enrol.
- First run: the setup token (≥ 190 bits when generated) is required once.
- API tokens: `idt_` + 40 base62 characters (≈ 238 bits), stored hashed, optional expiry,
  revocable, permissions ⊆ creator's. Kiosk tokens are forced to `overview:read` and are
  passed to `/tv` in the URL fragment (never sent to the server in the URL).
- Agent tokens: enrollment `ide_…` (single or limited use, 24 h default) exchanged for a
  per-agent `ida_…`, both stored hashed. Failed enrollments are audited.

### Authorization

Roles are permission sets (`admin` = `*`, `operator`, `viewer`, plus custom roles). Every
route declares its permission; search results are filtered per permission; realtime topics
are delivered only to holders of the topic's permissions. Account and token management
(`PATCH /auth/me`, password, 2FA, sessions, `POST /tokens`) require an interactive session.

### Transport and browser

- HSTS (2 years, `includeSubDomains`) when served over HTTPS.
- Built-in TLS: TLS 1.2+ with forward-secret AEAD suites only, hot reload of certificates.
- CSP with `connect-src` limited to the instance itself, `Permissions-Policy` denying
  camera, microphone, geolocation, payment and USB, `Cross-Origin-Opener-Policy` and
  `Cross-Origin-Resource-Policy: same-origin`, `Referrer-Policy: no-referrer`.
- The web UI self-hosts every asset (fonts included): no CDN, works air-gapped.
- Agents refuse plain `http://` servers unless `--insecure-http`; certificate pinning is
  available. The Proxmox integration refuses to disable TLS verification without a pin.

### Data at rest

Secrets are sealed with AES-256-GCM using `INFRADASH_SECRET_KEY`, with an AAD binding the
ciphertext to its row (for example `integration:<id>`), so a sealed value copied into another
row does not decrypt. Token, session and recovery-code values are only
stored as SHA-256 hashes. Database backups therefore contain no usable secret without the
key: store the key separately.

### Runtime

- Container: distroless static image, non-root (65532) with no effective capability,
  read-only root filesystem, `no-new-privileges`, database not published. ICMP monitors
  use unprivileged ICMP sockets (`net.ipv4.ping_group_range`).
- Server: no `panic` in request paths, internal errors logged with a request ID but never
  sent to clients, SQL with positional parameters only and allow-listed `ORDER BY`.
- Agent: hardened unit (see [agent-protocol.md §7](agent-protocol.md#filesystem-layout--service)).

## Accepted risks and limitations

These are deliberate trade-offs; review them against your environment.

- **Monitors and generic webhooks/HTTP integrations may target private and loopback
  addresses.** Monitoring internal services is the product's purpose. A user with
  `monitoring:write` or `integrations:write` can make the server connect to internal hosts
  (including the server itself, e.g. `127.0.0.1:5432`) and learn reachability, status codes
  and whether a keyword is present. Only cloud-metadata, link-local, multicast and
  unspecified addresses are refused. Grant these permissions to trusted operators only.
- **Outbound requests ignore `HTTP(S)_PROXY`**, so destination checks see the real
  address. Installations that must egress through a proxy cannot reach internet
  notification endpoints.
- **Webhook replay within ±300 s** is possible (no nonce store). Ingestion is idempotent and
  ended attacks cannot be reopened by webhooks, so the impact is limited.
- **Failed agent report authentication has no per-IP limit.** Guessing an `ida_` token is
  infeasible (≈ 238 bits); each attempt costs one indexed lookup.
- **Proxmox node identities are bound on first use.** The node reference of an agent's server asset
  is set by its first inventory carrying a Proxmox identity (or by the agentless integration). A
  compromised host whose server asset is not bound yet can claim a node name no asset holds in any
  cluster, then report (and re-parent) that cluster's guests and shared storages — not other clusters',
  nor other nodes' local storages. Nodes of one Proxmox cluster trust each other anyway (shared
  `/etc/pve`, root SSH keys). Bind nodes early and turn off Proxmox collection on agents of hosts that
  are not Proxmox nodes (agent settings); unexpected identity claims are logged as warnings.
- **Changing an integration's TLS pin or `verify_tls`** does not require re-entering its secrets;
  abusing that also needs a network position between the server and the configured host.
- **Docker group access** on an agent host is root-equivalent; it is opt-in and warned.
- **`VM.Monitor` on Proxmox VE 8** (needed for guest IPs) is not a read-only privilege; it is
  not granted by the installer (see [deployment.md](deployment.md#proxmox-ve-8-guest-ip-addresses)).
- **Single-instance state**: rate limiters, lockout counters for MFA, realtime tickets and
  notification damping live in memory and reset on restart. Run one server instance.
- **Anyone with `ddos:read`** can see the raw provider items stored as event details
  (generic HTTP integration, capped at 16 KiB).
- **Changing `INFRADASH_SECRET_KEY`** makes stored secrets unreadable (they are skipped and
  must be re-entered); there is no built-in key rotation yet.

## Hardening checklist

**Network**

- [ ] InfraDash is behind a TLS reverse proxy; port 8080 is not reachable from the internet
      (`INFRADASH_PUBLISH=127.0.0.1:8080`, or the Caddy override).
- [ ] `INFRADASH_PUBLIC_URL` is the HTTPS URL; `INFRADASH_TRUSTED_PROXIES` lists only the proxy.
- [ ] `INFRADASH_INSECURE_COOKIES` is `false`.
- [ ] PostgreSQL is not published (default) and uses a long random password.
- [ ] Consider restricting `/api/v1` and the UI to a VPN or allow-list; agents only need
      `/api/agent/v1/*` and `/install.sh`, DDoS webhooks only `/api/hooks/ddos/*`.

**Secrets**

- [ ] `INFRADASH_SECRET_KEY` generated with `openssl rand -base64 32`, stored in a password
      manager, `deploy/.env` is mode `0600`.
- [ ] Backups (`pg_dump`) are encrypted or access-controlled and stored apart from the key.
- [ ] `INFRADASH_SETUP_TOKEN` removed from the environment after setup.

**Accounts**

- [ ] 2FA enabled for every administrator; *Require 2FA* turned on in Settings.
- [ ] Named accounts with least-privilege roles; `monitoring:write`, `integrations:write`,
      `users:write` and `settings:write` given to trusted people only.
- [ ] API tokens have an expiry and the minimum permissions; kiosk tokens only for wall screens.
- [ ] Session lifetime (Settings → Security) matches your policy.
- [ ] The audit log is reviewed (Admin → Audit), retention set (`audit.retention_days`).

**Agents**

- [ ] Agents connect over HTTPS (no `--insecure-http`); pin the certificate when it is self-signed.
- [ ] Docker access granted only where container inventory is needed.
- [ ] Enrollment tokens are single-use with short expiry; unused tokens revoked.
- [ ] Decommissioned hosts: `install.sh --uninstall`, and the agent revoked in the UI.
- [ ] Proxmox: the API token is PVEAuditor only; `VM.Monitor` only if you accept it (PVE 8).

**Operations**

- [ ] Images pinned to a version and updated regularly (watch the CHANGELOG and advisories).
- [ ] Health monitored (`/readyz`); logs shipped somewhere you watch (`json` format).
- [ ] Restores tested.
