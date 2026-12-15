# InfraDash — guide for contributors and AI agents

Self-hosted infrastructure dashboard: servers, VMs, containers, IPAM, storage, backups,
bandwidth, monitoring, topology graph, anti-DDoS, access management. Go server + Go agent
+ Go TUI installer + React SPA. Code is clean, split into many small files, security first.

## Read before coding
* `docs/architecture.md` — layout, conventions, security model, status model, table ownership
* `docs/api.md` — REST contract (server modules AND `web/src/api/types` must match it exactly)
* `docs/agent-protocol.md` — agent ↔ server protocol, reconciliation rules, installers
* `internal/server/db/migrations/*.sql` — the schema (source of truth)
* Shared Go packages already implemented — reuse them, don't re-invent:
  `internal/server/{httpx,identity,events,secrets,ratelimit,audit,settings,livecache,apitypes,core,db,config}`, `pkg/protocol`

## Commands
* Go build/vet (only your packages while others work in parallel): `go build ./internal/server/modules/ipam/... && go vet ./internal/server/modules/ipam/...`
* Go tests: `go test ./internal/server/modules/ipam/...` (DB tests need `INFRADASH_TEST_DATABASE_URL`, otherwise `t.Skip`)
* Throwaway DB for tests: `docker run -d --rm --name <unique-name> -e POSTGRES_PASSWORD=test -p <free-port>:5432 postgres:17-alpine` (use a unique name/port; stop it when done)
* Web (in `web/`): `pnpm install`, `pnpm dev`, `pnpm typecheck`, `pnpm lint`, `pnpm test`, `pnpm build`

## Hard rules
* **Never run `go mod tidy`** and do not add Go dependencies: everything needed is pinned in `go.mod`
  (see `internal/tools/tools.go`). Do not add npm dependencies outside the web foundation step.
* Only create/modify files inside the paths you own for your task. If you need a change in a
  shared package, describe it in your final report instead of editing it.
* SQL: positional parameters only; dynamic ORDER BY through an allow-list. Never log secrets,
  tokens or passwords. Secrets at rest go through `secrets.Box` with an AAD binding them to their row.
* Every route declares its permission (`identity.Require(...)`); every mutation writes an audit entry.
* Return `*httpx.Error` for client errors; never leak internal errors to clients.
* Respect the JSON contract in `docs/api.md` exactly (field names, nullability: nullable fields are
  `null`, never omitted; lists never `null`).
* One concern per file; keep files focused (< ~400 lines). Comment the *why*, not the *what*.
* Write unit tests for pure logic (parsers, calculators, validators, state machines).
