# Browser end-to-end scenarios

Python [Playwright](https://playwright.dev/python/) scripts that drive the
real SPA, served by a real InfraDash server on a throwaway PostgreSQL. They
are not part of the web build: Vite, TypeScript, ESLint and Vitest only look
at `src/`, and nothing here is imported by the app.

Every page the scenarios open is watched for:

- console errors and warnings (React warnings too, with the dev server),
  uncaught exceptions and CSP violations;
- HTTP answers of 400 and above, and failed requests, unless the flow
  provokes them on purpose (`watch.expect(...)`);
- raw i18n keys and `{{placeholders}}` in visible text, `aria-label`,
  `placeholder`, `title` and `alt`;
- controls whose accessible name hides their visible text (WCAG 2.5.3),
  and `aria-label`s on elements that cannot be named (`span`, `p`, `code`);
- horizontal overflow on a 390 px phone.

Functional checks read the result back through the API (`watch.check`).
The `contract` scenario compares the live JSON of every GET the SPA makes
with the interfaces in `src/api/types` (unknown keys, omitted required keys,
`null` where the type does not allow it), recursively.

## Setup (once)

```sh
python3 -m venv /tmp/e2e-web/venv
/tmp/e2e-web/venv/bin/pip install -r web/e2e/requirements.txt
/tmp/e2e-web/venv/bin/python -m playwright install chromium
```

## Run

Start a server with the UI embedded on a fresh database, logging to a file
(the setup scenario reads the setup token from it):

```sh
docker run -d --rm --name e2e-web-pg -e POSTGRES_PASSWORD=test -e POSTGRES_DB=infradash \
  -p 127.0.0.1:55441:5432 postgres:17-alpine
make web && go build -o /tmp/e2e-web/bin/infradash-server ./cmd/infradash-server
go build -o /tmp/e2e-web/bin/infradash-agent ./cmd/infradash-agent

INFRADASH_DATABASE_URL='postgres://postgres:test@127.0.0.1:55441/infradash?sslmode=disable' \
INFRADASH_SECRET_KEY="$(head -c 32 /dev/urandom | base64)" \
INFRADASH_LISTEN=127.0.0.1:18091 INFRADASH_PUBLIC_URL=http://127.0.0.1:18091 \
INFRADASH_INSECURE_COOKIES=true INFRADASH_DIST_DIR=dist INFRADASH_LOG_FORMAT=text \
  /tmp/e2e-web/bin/infradash-server > /tmp/e2e-web/server.log 2>&1 &
```

Then, from `web/e2e/`:

```sh
/tmp/e2e-web/venv/bin/python run.py --base-url http://127.0.0.1:18091 \
  --server-log /tmp/e2e-web/server.log --agent-bin /tmp/e2e-web/bin/infradash-agent
```

Name scenarios to run only some of them (`run.py crawl ipam`). Screenshots,
`state.json` (ids of the fixtures, kiosk token, 2FA secret while enabled)
and `report.json` go to `--out` (default `/tmp/e2e-web`). The exit code is
1 when any issue was recorded. Stop the server and the container when done.

To also catch React development warnings, point `--base-url` at the Vite
dev server (`INFRADASH_API_TARGET=http://127.0.0.1:18091 pnpm dev`).

## Scenarios

| Name           | Covers                                                                                                   |
| -------------- | -------------------------------------------------------------------------------------------------------- |
| `setup`        | First-run wizard through the UI: wrong token, then the token from the server log                         |
| `seed`         | Realistic fixtures through the API: locations, servers, VMs, containers, IPAM, storage, backups, DDoS    |
| `crawl`        | Every page and tab in English/dark, French/light and at 390 px                                           |
| `inventory`    | Locations and servers/VMs/containers: sheets, `?create=1`, filters, views, edit, maintenance, delete     |
| `ipam`         | Subnet create, allocate next free, assign from the grid (mouse and keyboard), edit, release, delete      |
| `storage`      | Pools, allocations on the pool page, backup targets and jobs, job report                                 |
| `monitoring`   | HTTP and TCP monitors, refused target, check now, pause, edit, delete, events filters                    |
| `topology`     | Auto-arrange, drag a node, save a layout, reload keeps the position, default, delete, panel, filters     |
| `ddos`         | Live attack through the signed webhook (realtime, no reload), details, CIDR and status filters           |
| `integrations` | Schema forms, server validation shown on fields, test, edit with kept secrets; signed webhook channel    |
| `agents`       | Enrollment wizard with the real agent binary until the wizard sees it, live metrics, revoke, delete      |
| `admin`        | Roles, users (forced password change, restricted UI), API and kiosk tokens, audit, settings, leave guard |
| `a11y`         | Keyboard: open, focus trap, Escape, focus return for sheets and confirms; command palette; skip link     |
| `tv`           | `/tv` with a session, then as a kiosk from `/tv#token=…` in a clean browser, live update                 |
| `contract`     | JSON of every GET the SPA reads against `src/api/types` (agent routes: checked live by `agents`)         |
| `auth`         | Sign out, wrong password, `?next=`, 2FA enable, sign-in with TOTP and a recovery code, sessions, disable |

The order matters (`seed` before the page scenarios, `admin` creates the
kiosk token `tv` uses); `run.py` without names runs them in that order.
