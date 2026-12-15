# InfraDash web

The single-page application of InfraDash: React 19, TypeScript (strict),
Vite, Tailwind CSS v4. The Go server serves the built files from `dist/` and
the JSON API under `/api/v1` (contract: `docs/api.md`).

## Quick start

```sh
pnpm install
pnpm dev        # http://localhost:5173, proxies /api (with WebSocket), /install.sh and /healthz to 127.0.0.1:8080
```

The proxy target can be changed with `INFRADASH_API_TARGET=http://host:port pnpm dev`.

Vite 8 locks the dev server per project: a second `pnpm dev` in the same
checkout refuses to start while the first runs. To run another one (for
example on a second port), use
`pnpm exec vite --port <n> --strictPort --bypass-lock`.
On a fresh server, open `/setup` and paste the setup token printed in the
server log (`Setup token: ...`).

| Script                              | What it does                                                |
| ----------------------------------- | ----------------------------------------------------------- |
| `pnpm dev`                          | Dev server with HMR.                                        |
| `pnpm build`                        | Type-check, then build to `dist/`.                          |
| `pnpm preview`                      | Serves `dist/` with the production CSP headers (port 4173). |
| `pnpm typecheck`                    | `tsc -b`.                                                   |
| `pnpm lint`                         | ESLint, zero warnings allowed.                              |
| `pnpm test` / `pnpm test:watch`     | Vitest (jsdom, Testing Library).                            |
| `pnpm format` / `pnpm format:check` | Prettier.                                                   |

All five checks (`typecheck`, `lint`, `test`, `build`, `format:check`) must
pass before merging.

## Layout

```
src/
  main.tsx              entry: styles, i18n, theme, <App/>
  app/                  router, providers, guards (auth, kiosk), app-level pages, sync components
  api/                  HTTP client, errors, query keys, API types (see src/api/README.md)
  components/
    ui/                 design-system primitives (Button, Dialog, Select, Tabs...)
    data/               data display (DataTable, StatTile, UsageBar, StatusBadge, charts/...)
    forms/              react-hook-form + zod fields (FormTextField, FormSelectField...)
    layout/             app shell (sidebar, top bar, command palette, placeholders)
    auth/               permission gates (Can, RequirePermission, ForbiddenScreen)
    brand/              logo
  features/<feature>/   one folder per product area (owned by its team)
  i18n/                 i18next setup and locales/<lng>/<namespace>.json
  lib/                  formatting, IP helpers, permissions, realtime, theme, hooks, storage
  styles/               tokens, Tailwind theme, base styles, animations, utilities
  dev/                  /dev/ui style guide (development builds only)
public/                 favicon, robots.txt, theme-init.js (pre-paint theme script)
```

Path alias: `@/` is `src/`. One concern per file; keep files short (under
300 to 400 lines). Every exported identifier gets a doc comment.

## Building a feature

Feature teams own `src/features/<feature>/` and their namespace files
`src/i18n/locales/{en,fr}/<feature>.json`. Everything else is shared; ask the
foundation owners for changes there.

### 1. Routes

Each feature exports `routes: RouteObject[]` from `routes.tsx`;
`app/router.tsx` mounts them inside the authenticated shell. Pages are lazy so
each feature is its own chunk:

```tsx
// features/storage/routes.tsx
export const routes: RouteObject[] = [
  {
    path: 'storage',
    handle: {
      crumb: 'storage:storage.title',
      permission: PERMISSIONS.storageRead,
    } satisfies RouteHandle,
    children: [
      {
        index: true,
        lazy: async () => ({ Component: (await import('./pages/StoragePage')).StoragePage }),
      },
      {
        path: 'pools/:id',
        handle: { crumb: 'storage:pool.title' } satisfies RouteHandle,
        lazy: async () => ({ Component: (await import('./pages/PoolPage')).PoolPage }),
      },
    ],
  },
]
```

`RouteHandle` (`@/lib/routing`):

- `crumb`: i18n key of the breadcrumb.
- `permission` and `permissionMode`: the shell shows a 403 screen when the
  user lacks them. The check covers the route and its children.
- `fullBleed`: the page fills the content area with no padding or max width
  (topology canvas).

A detail page appends the entity name to the breadcrumb with
`useTopbarCrumb(name)` from `@/components/layout`.

Every path of `docs/api.md` section 10 already has a route and a
`FeaturePlaceholder` page. Replace the placeholder; keep the path.

### 2. Pages

```tsx
export function StoragePage() {
  const { t } = useTranslation('storage')
  return (
    <>
      <PageHeader
        title={t('storage.title')}
        description={t('storage.description')}
        actions={
          <Can perm={PERMISSIONS.storageWrite}>
            <Button variant="primary" icon={<Plus />}>
              {t('pools.add')}
            </Button>
          </Can>
        }
      />
      ...
    </>
  )
}
```

- `PageHeader` also sets the browser tab title.
- One primary button per view, placed last in `actions`.
- Every async area has three designed states: `Skeleton` or the `loading`
  prop while loading, `EmptyState` when empty, `ErrorState` (or `DataTable`'s
  `error` prop) on failure.
- Create dialogs open when the URL has `?create=1`. The command palette's
  "Add a server" and similar actions link to `/servers?create=1`,
  `/vms?create=1`, `/containers?create=1`, `/ipam?create=1`,
  `/monitoring?create=1` and `/agents?create=1`. Remove the parameter when
  the dialog closes.
- Page-specific palette commands: `useRegisterCommands(useMemo(() => [...], deps))`
  from `@/components/layout`.

### 3. Data

Read `src/api/README.md`. In short: put query-key factories and hooks in
`features/<feature>/api.ts`; start every key with a root from `queryRoots`;
pass `signal` to the client; invalidate roots after mutations; use
`applyApiErrorToForm` for 422 responses.

### 4. Permissions

Permission strings live in `PERMISSIONS` (`@/lib/permissions`); the user's
list comes from `me.permissions` (`*` grants everything).

| Need            | Use                                                       |
| --------------- | --------------------------------------------------------- |
| Hide a button   | `<Can perm={PERMISSIONS.assetsWrite}>...</Can>`           |
| Branch in code  | `usePermission(PERMISSIONS.ipamWrite)`                    |
| Guard a section | `<RequirePermission perm={...}>` (renders the 403 screen) |
| Guard a route   | `handle.permission`                                       |

The server enforces every permission; the UI only hides what would fail.

### 5. Realtime

`@/lib/realtime` keeps one WebSocket per tab, reconnects with backoff, and
refreshes query roots when topics emit (table in `src/api/README.md`).

```ts
useRealtimeEvent('status', (msg) => { ... }, { event: 'asset.status_changed' })
useRealtimeTypedEvent('ddos.event_started', 'ddos', (data) => notify.warning(...))
const live = useLiveMetrics(assetId)      // latest CPU, memory, rx/tx for one asset, or null
const total = useBandwidthTotal()         // fleet rx/tx and capacity, or null (also while offline)
const state = useRealtimeStatus()         // 'idle' | 'connecting' | 'open' | 'reconnecting' | 'closed'
```

Handlers may change between renders without resubscribing. Do not open
sockets or poll for live numbers yourself.

### 6. Forms

`useZodForm(schema, options)` plus the `Form*Field` components from
`@/components/forms`. Validation messages are i18n keys
(`z.string().min(1, 'common:validation.required')`); `zs` has shared
schema pieces (`requiredString`, `email`, `ip`, `cidr`, `httpUrl`,
`nullableNumber`, `nullableId`, `tags`, `attributes`). `SubmitButton` disables itself while
submitting; `FormError` shows the root error.

### 7. Translations

- Drop `locales/en/<ns>.json` and `locales/fr/<ns>.json`. The namespace is
  the file name; nothing else to register. Both languages must have the same
  keys (a test checks this).
- Use `useTranslation('<ns>')`. Shared words are in `common` (actions,
  statuses, units, errors, validation) and shell text in `layout`.
- Plurals use i18next suffixes (`_one`, `_other`; French also needs `_many`).
- Never build sentences by concatenation; use interpolation or `<Trans>`.
- In strings rendered with `<Trans>`, do not name a tag `<link>`: i18next
  treats it as a void HTML element and silently renders nothing. Use another
  name (`<profile>`, `<agents>`) and map it in `components`.

### 8. Formatting

Never format numbers or dates by hand. `@/lib/format` follows the UI
language:

| Value                | Component                                  | Function                                                       |
| -------------------- | ------------------------------------------ | -------------------------------------------------------------- |
| Bytes (binary units) | `<Bytes value={n} />`                      | `formatBytes`                                                  |
| Bits per second      | `<Bitrate value={bps} />`                  | `formatBitrate`, `formatMbps`                                  |
| Percent              | `<Percent value={42.5} />`                 | `formatPercent`                                                |
| Plain number         | `<Num value={n} />`                        | `formatNumber`                                                 |
| Relative time, live  | `<TimeAgo date={ts} />`                    | `formatRelative`                                               |
| Date, time           |                                            | `formatDate`, `formatDateTime`, `formatTime`, `formatDuration` |
| IP, CIDR             | `<IPAddress value={ip} />` (copy on hover) | `isIP`, `isCIDR`, `compareIPs` (`@/lib/ip`)                    |

Missing values render as `EMPTY_VALUE` (an em dash).

## Design system

Open `/dev/ui` in development for the live catalogue in both themes and
languages. The direction is "calm mission control": layered ink surfaces, one
ion-blue accent used sparingly, and status colours reserved for state.

- **Colour tokens** (Tailwind utilities): surfaces `bg`, `surface-1/2/3`,
  `surface-inset`; text `fg`, `fg-muted`, `fg-subtle`, `fg-faint`; lines
  `line-subtle`, `line`, `line-strong`; `accent`; statuses `up`, `down`,
  `degraded`, `unknown`, `maintenance` (each with `-solid` and `-soft`);
  charts `chart-1` to `chart-8`. Tailwind's default palette is removed, so
  only tokens exist.
- **Status is never colour alone.** Each status has a shape (up: filled
  dot, down: pulsing dot, degraded: diamond, unknown: ring, maintenance:
  square) and a label. Use `StatusBadge` and `StatusDot` with
  `statusTone()` from `@/lib/status`.
- **Type:** Archivo for text, `font-display` (Archivo at 112% width) for
  titles and figures, Martian Mono (`font-mono`) for IPs, IDs and commands.
  Add `numeric` to columns of numbers for tabular figures.
- **Charts:** `LineChart`, `AreaChart`, `BandwidthChart` and `Sparkline`.
  One y-axis, series colours in fixed order (`seriesColor(i)`), a legend for
  two or more series, a crosshair tooltip.
- **Motion:** `motion/react` for state changes. `MotionConfig` follows the
  user's reduced-motion setting; CSS animations add `motion-reduce:` variants.

Accessibility rules: every control has a visible label or `aria-label`
(`IconButton` requires `label`); keyboard focus is always visible; dialogs
trap focus and restore it; tables have a `caption`; live regions announce
async results; contrast is checked in both themes.

## Security

- **CSP.** The production policy (`vite.config.ts`, mirrored by
  `pnpm preview`) has no `'unsafe-inline'` or `'unsafe-eval'` for scripts.
  The theme is applied before first paint by `public/theme-init.js`, an
  external file, so `index.html` contains no inline script. `style-src` needs
  `'unsafe-inline'` because Radix and sonner inject `<style>` elements.
  The elkjs layout worker is a same-origin file, so `worker-src 'self'`
  is enough (no `blob:`).
- **Sessions.** The session cookie is HttpOnly. The CSRF token from
  `/auth/me` stays in memory and goes in `X-CSRF-Token` on unsafe methods.
- **Kiosk.** `/tv#token=idt_...` moves the token from the URL fragment to
  `sessionStorage` and strips it from the address bar. Leaving `/tv` ends
  kiosk mode.
- **Redirects.** `?next=` only accepts same-origin paths (`safeNext` in
  `features/auth/lib/nextParam.ts`).
- **No eval.** Import `z` from `@/lib/zod`, never from `zod` (ESLint
  enforces it): the wrapper turns on zod's jitless mode, so validation never
  calls `new Function()`, which the CSP blocks.
- **No secrets** in storage, URLs, query keys, logs or error reports.
  `SecretReveal` shows one-time secrets (agent tokens, API tokens) and never
  persists them.

## What the Go server must provide

1. Serve `dist/` with an SPA fallback: unknown extension-less paths outside
   `/api`, `/install.sh`, `/healthz` and `/static` return `index.html`
   (`/assets/:id` is the asset detail page, a plain SPA route).
2. Send the CSP from `vite.config.ts` (`productionCsp`) plus
   `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer` on
   HTML responses.
3. Cache `/static/*` (hashed build output, `build.assetsDir`) as immutable;
   serve `index.html` and `theme-init.js` with `Cache-Control: no-cache`.

## Development tools

- `/dev/ui`: style guide with every component and state (development only;
  not in production builds).
- TanStack Query devtools are opt-in so the floating button stays off
  screenshots: run `localStorage.setItem('infradash.devtools', '1')` in the
  console and reload.
- Tests live next to the code (`*.test.ts(x)`). Test pure logic first
  (formatters, parsers, reducers), then components through Testing Library
  queries by role and label.
