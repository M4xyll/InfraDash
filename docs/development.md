# Development

How to build, run and test InfraDash locally. Conventions and ownership rules are in
[architecture.md](architecture.md); the contribution workflow in
[CONTRIBUTING.md](../CONTRIBUTING.md).

## Toolchain

| Tool | Version | Used for |
|---|---|---|
| Go | 1.27 (`go.mod`) | server, agent, installer |
| Node.js | 26 | web UI |
| pnpm | 12 | web dependencies (`web/pnpm-lock.yaml`) |
| Docker | any recent | PostgreSQL for dev and tests, image builds |
| GNU make, bash | | `Makefile` |
| shellcheck | optional | `deploy/install.sh` (CI runs it) |

Go dependencies are pinned in `go.mod` (tool-only ones in `internal/tools/tools.go`): **do
not run `go mod tidy`** and do not add modules without discussing it first. The same goes
for npm packages.

## Running locally

```sh
make dev-server   # terminal 1: PostgreSQL container (infradash-dev-pg, 127.0.0.1:55431) + server on :8080
make dev-web      # terminal 2: Vite on http://localhost:5173 (HMR), proxies /api, /install.sh, /healthz
```

`make dev-server` sets `INFRADASH_DEV=true` (CORS for the Vite origin, text logs),
`INFRADASH_INSECURE_COOKIES=true` (plain HTTP) and `INFRADASH_DIST_DIR=dist`. A dev
secret key is generated once into `.dev/secret.key` (git-ignored) so stored secrets stay
readable across runs. Any `INFRADASH_*` variable you export overrides the defaults.
Open <http://localhost:5173/setup> and paste the setup token from the server output.

To try agents locally, build them with `make dist` (served from `dist/` by the dev server),
then enroll a container or VM against `http://<your-ip>:8080` with `--insecure-http`.

`make dev-db-stop` stops PostgreSQL (data is kept in the `infradash-dev-pg` volume).

## Make targets

| Target | What it does |
|---|---|
| `make web` | `pnpm install --frozen-lockfile && pnpm build`, then copies `web/dist` into `internal/server/webui/dist` (embedded by the server) |
| `make build` | `bin/infradash-server`, `bin/infradash-agent`, `bin/infradash-installer` for this machine (`VERSION` from `git describe`) |
| `make all` | `web` then `build` |
| `make dist` | static linux amd64/arm64 agent and installer + `checksums.txt` into `dist/` |
| `make release` | `web` + `dist` + linux amd64/arm64 servers, one `checksums.txt` (what the release workflow publishes) |
| `make docker` / `make docker-multi` | container image (local platform / `PLATFORMS` with buildx; `PUSH=1` to push `IMAGE`) |
| `make test` | Go unit tests (database tests skip) and web tests |
| `make test-db` | every Go test with `-race` against a throwaway PostgreSQL (`TEST_DB_NAME`, `TEST_DB_PORT` to run several at once) |
| `make lint` | gofmt check, `go vet`, ESLint, `tsc`, Prettier check |
| `make fmt` | gofmt + Prettier |
| `make clean` | removes `bin/`, `dist/`, `web/dist` and the embedded SPA copy |

Without `make web`, the server embeds a placeholder page explaining how to build the UI,
so Go builds and tests never need Node.

## Tests

- **Go unit tests** cover pure logic (parsers, validators, calculators, state machines):
  `go test ./...`.
- **Go database tests** run when `INFRADASH_TEST_DATABASE_URL` points to a PostgreSQL
  server; each test creates and drops its own database, so packages run in parallel:
  ```sh
  docker run -d --rm --name my-test-pg -e POSTGRES_PASSWORD=test -p 127.0.0.1:55499:5432 postgres:17-alpine
  INFRADASH_TEST_DATABASE_URL="postgres://postgres:test@127.0.0.1:55499/postgres?sslmode=disable" go test -race ./...
  docker stop my-test-pg
  ```
  `INFRADASH_TEST_LOG=1` prints server logs during tests.
- **Web**: `pnpm test` (Vitest + Testing Library, jsdom). All five checks must pass:
  `pnpm typecheck`, `pnpm lint`, `pnpm format:check`, `pnpm test`, `pnpm build`.
- **Installer script**: `shellcheck --shell=bash deploy/install.sh`.
- **Backend end to end**: `scripts/e2e/run.sh` builds the server, the agent and the dist
  artifacts, starts a throwaway PostgreSQL in Docker and a server, then runs
  `scripts/e2e/e2e.py` (Python, standard library), which drives the API and a real agent
  (`scripts/e2e/run.sh --only D,E -v` runs some scenarios). It needs Go, Docker, Python 3
  and curl; the ICMP monitor scenarios need `net.ipv4.ping_group_range` to include your GID
  (e.g. `sudo sysctl net.ipv4.ping_group_range="0 2147483647"`). Ports, container name and
  `E2E_KEEP=1` are documented in the script's header.
- **Browser end to end**: `web/e2e/` holds Python Playwright scenarios that drive the real
  SPA against a real server (console errors, failed requests, raw i18n keys, accessible
  names, the live JSON against `web/src/api/types`). Setup and run instructions are in
  [`web/e2e/README.md`](../web/e2e/README.md); they are not part of `pnpm test`.

## Continuous integration

`.github/workflows/`:

| Workflow | Trigger | Jobs |
|---|---|---|
| `ci.yml` | push to `main`, pull requests | gofmt, `go vet`, host + arm64 builds, `go test -race` with a PostgreSQL service; web typecheck/lint/format/test/build; shellcheck; multi-arch image build + `docker compose` smoke test |
| `codeql.yml` | push, PR, weekly | CodeQL for Go, JavaScript/TypeScript and GitHub Actions (`security-extended`) |
| `release.yml` | tag `v*` | `make release` → GitHub release with binaries and `checksums.txt`; multi-arch image to `ghcr.io` with SBOM and provenance |

Dependabot (`.github/dependabot.yml`) proposes weekly grouped updates for Go modules, npm,
GitHub Actions and Docker base images, after a 7-day cool-down.

## Releasing

1. Update `CHANGELOG.md` (move *Unreleased* to the new version).
2. Tag and push: `git tag -s v0.2.0 -m "v0.2.0" && git push origin v0.2.0`.
3. The release workflow publishes the binaries and `ghcr.io/<owner>/infradash:0.2.0`
   (`0.2`, and `latest` for non-prerelease tags). Tags with a suffix (`v0.2.0-rc.1`) are
   marked as pre-releases.

The version string comes from `-ldflags "-X main.version=…"` in every binary (`make`
derives it from `git describe`, the image from the `VERSION` build argument).

## Repository map

```
cmd/                     entry points (server, agent, installer)
internal/server/         server: app wiring, auth, middleware, realtime, modules/<feature>
internal/agent/          agent: collectors, transport, runner, CLI
internal/installer/      premium installer: steps (shared logic), TUI, plain mode
pkg/protocol, pkg/proxmox  shared by server and agent
web/                     React SPA (see web/README.md)
deploy/                  install.sh, systemd unit, compose, reverse-proxy examples
docs/                    architecture, API, agent protocol, deployment, security, …
```

Adding a server module: create `internal/server/modules/<name>/` following the module
anatomy in [architecture.md §2](architecture.md#module-anatomy-server), then register it
with one line in `internal/server/app/modules.go`. Every route declares its permission,
every mutation writes an audit entry, and `docs/api.md` plus `web/src/api/types` are
updated in the same change.
