# Contributing to InfraDash

Thanks for helping! This guide explains the workflow and the conventions every change
follows. Security issues: see [SECURITY.md](SECURITY.md), never a public issue.

## Before you start

- For anything larger than a small fix, open an issue first to agree on the approach.
- Read [docs/architecture.md](docs/architecture.md) (layout, conventions, security model,
  table ownership), [docs/api.md](docs/api.md) (the REST contract) and, for agent work,
  [docs/agent-protocol.md](docs/agent-protocol.md). The SQL migrations in
  `internal/server/db/migrations/` are the schema's source of truth.
- Set up your environment with [docs/development.md](docs/development.md).

## Workflow

1. Fork, then branch from `main` (`feat/ipam-bulk-import`, `fix/agent-zfs-detection`…).
2. Make focused commits with clear messages (imperative mood: "Add …", "Fix …"); explain
   the *why* in the body when it is not obvious.
3. Run the checks locally:
   ```sh
   make lint        # gofmt, go vet, ESLint, tsc, Prettier
   make test        # Go unit tests + web tests
   make test-db     # Go tests with -race against PostgreSQL (needs Docker)
   shellcheck --shell=bash deploy/install.sh   # when touching it
   scripts/e2e/run.sh   # backend end to end (Docker; ICMP needs net.ipv4.ping_group_range, see its header)
   ```
   For UI changes, also run the browser scenarios in `web/e2e/` (see `web/e2e/README.md`).
4. Open a pull request using the template; CI (Go, web, shellcheck, Docker build, CodeQL)
   must be green. Keep PRs reviewable: one concern per PR.
5. Update `CHANGELOG.md` under *Unreleased* for user-visible changes, and the docs.

## Conventions

### General

- **Security first.** Never log or return secrets, tokens or passwords. Secrets at rest go
  through `secrets.Box` with an AAD binding them to their row.
- **Small, focused files** (one concern per file, roughly < 400 lines). Comment the *why*,
  not the *what*.
- **No new dependencies** without prior discussion: Go modules are pinned in `go.mod`
  (never run `go mod tidy` casually; tool dependencies live in `internal/tools/tools.go`),
  npm packages in `web/pnpm-lock.yaml`.
- Write unit tests for pure logic (parsers, calculators, validators, state machines) and
  database tests for repositories (skipped without `INFRADASH_TEST_DATABASE_URL`).

### Go (server, agent, installer)

- Go 1.27, standard library first, `log/slog`, `chi`, `pgx`. Reuse the shared packages
  (`httpx`, `identity`, `events`, `secrets`, `ratelimit`, `audit`, `settings`,
  `livecache`, `apitypes`, `core`, `db`, `config`, `pkg/protocol`) instead of re-inventing them.
- SQL: **positional parameters only**; dynamic `ORDER BY` through an allow-list.
- Every route declares its permission (`identity.Require(...)`); every mutation writes an
  audit entry.
- Return `*httpx.Error` for client errors; never leak internal errors to clients.
- Context everywhere, a timeout on every outbound call, no `panic` in request paths.
- A module writes only the tables it owns (architecture.md §6); cross-module reactions go
  through the event bus.

### REST contract

- `docs/api.md`, the server and `web/src/api/types` must match **exactly**: field names,
  `snake_case`, nullability (nullable fields are `null`, never omitted; lists are never
  `null`). Change all three in the same PR.
- Lists use `{ items, total, limit, offset }`; errors use the standard envelope.

### Web

- React 19 + TypeScript strict, TanStack Query, Tailwind CSS v4, `react-i18next`.
- Every user-visible string is translated in **English and French**
  (`web/src/i18n/locales/{en,fr}/<feature>.json`).
- Feature code stays in `web/src/features/<feature>/`; shared components in
  `web/src/components/`. No external CDN (strict CSP, air-gapped installs).
- `pnpm typecheck`, `pnpm lint`, `pnpm format:check`, `pnpm test` and `pnpm build` must pass.

### Agent and installers

- Agents stay **outbound-only**: never add a listening port.
- Installers are idempotent and must keep `install.sh` and the premium installer in sync
  (same flags, same steps; logic in `internal/installer/steps`).
- Tokens are passed through environment variables or stdin, never argv (the dashboard's
  one-liner prepends `INFRADASH_ENROLL_TOKEN=…` to the script on stdin, because the argv of
  `sudo`/`bash` is world-readable and logged); downloads are verified against `checksums.txt`.
- The systemd unit exists in three copies (`internal/installer/steps/unit.go`, `install.sh`,
  `deploy/systemd/`); a test keeps them identical.

## Licensing of contributions

The project license has not been chosen yet. By contributing you agree that your
contribution may be distributed under the license the project owner selects.

## Code of conduct

Be respectful and constructive. Harassment or personal attacks are not tolerated in issues,
pull requests or any other project space.
