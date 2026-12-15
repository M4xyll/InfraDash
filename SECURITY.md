# Security policy

InfraDash stores a map of your infrastructure and credentials for third-party APIs, and
runs agents on your servers. We take vulnerabilities seriously and appreciate responsible
disclosure.

## Supported versions

| Version | Supported |
|---|---|
| Latest minor release (`0.1.x` today) | Yes |
| Older releases | No — please upgrade |
| `main` branch | Best effort |

Fixes ship as patch releases (container image and binaries) with a GitHub security advisory.

## Reporting a vulnerability

**Do not open a public issue, discussion or pull request for a vulnerability.**

Report it privately through GitHub: **Security → Report a vulnerability** on the repository
(private vulnerability reporting). If that is not possible, contact the maintainers
privately and ask for a secure channel before sending details.

Please include:

- the affected component (server, agent, installer, web UI, container image) and version;
- a description of the issue and its impact;
- steps to reproduce or a proof of concept (against your own test instance);
- any suggested fix or mitigation.

Never include real tokens, passwords, `INFRADASH_SECRET_KEY` values or data from someone
else's infrastructure.

## What to expect

| Step | Target |
|---|---|
| Acknowledgement | within 3 working days |
| Initial assessment (validity, severity) | within 10 working days |
| Fix or mitigation | depends on severity; critical issues are prioritised over everything else |
| Disclosure | coordinated with you, normally when a fixed release is available, at the latest 90 days after the report |

We credit reporters in the advisory unless you prefer to stay anonymous.

## Scope

In scope: the code in this repository — `infradash-server`, `infradash-agent`,
`infradash-installer`, `deploy/install.sh`, the web UI, the `Dockerfile` and the
deployment examples in `deploy/`.

Out of scope:

- vulnerabilities in third-party services (Proxmox VE, OVHcloud, Discord…) or in
  dependencies that are not exploitable through InfraDash (report them upstream; tell us
  if InfraDash is affected);
- deployments that ignore the documented requirements (e.g. no TLS while
  `INFRADASH_INSECURE_COOKIES=true`, untrusted networks in `INFRADASH_TRUSTED_PROXIES`);
- behaviour documented as an accepted risk in [docs/security.md](docs/security.md#accepted-risks-and-limitations)
  (e.g. monitors may target private addresses), unless you find a way around its stated limits;
- denial of service requiring unrealistic resources, social engineering, physical access.

## Safe harbour

We will not pursue legal action against good-faith research that respects this policy:
test only against instances you own, do not access or modify data that is not yours,
do not degrade service for others, and give us reasonable time to fix before disclosure.

## Hardening

See [docs/security.md](docs/security.md) for the threat model and the hardening checklist,
and [docs/deployment.md](docs/deployment.md) for a secure installation.
