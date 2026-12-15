## What and why

<!-- What does this change, and why is it needed? Link the issue (Fixes #…). -->

## How it was tested

<!-- Commands run and scenarios checked (see docs/development.md). -->

## Checklist

- [ ] `make lint` and `make test` pass (`make test-db` for database code).
- [ ] The REST contract (`docs/api.md`) and `web/src/api/types` still match, or both were updated.
- [ ] New routes declare their permission and every mutation writes an audit entry.
- [ ] No secret, token or password can reach logs, API responses or audit metadata.
- [ ] No new Go module or npm package (or it was discussed first).
- [ ] User-visible strings are translated (en + fr) and docs/CHANGELOG are updated.
