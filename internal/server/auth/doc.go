// Package auth implements authentication for InfraDash: first-run setup,
// password login with progressive lockout, TOTP two-factor authentication
// with recovery codes, cookie sessions with CSRF protection, API/kiosk bearer
// tokens, and the HTTP endpoints of docs/api.md §1.
//
// Integration (package app):
//
//	svc, _ := auth.New(deps)
//	router.Use(svc.Authenticate)          // soft: stores an *identity.Principal
//	api.Use(svc.CSRF)                      // cookie sessions + unsafe methods
//	authed.Use(identity.RequireAuth, svc.Enforce2FASetup)
//	mod := svc.Module()                    // core.Module + PublicAPIRoutes + Starter
//
// Security notes:
//   - Passwords are hashed with argon2id; at most four hashes are computed
//     concurrently so a burst of logins cannot exhaust memory.
//   - Session and API tokens are high-entropy random strings; only their
//     SHA-256 is stored. Session tokens rotate on login and after 2FA.
//   - Login failures always return the same generic 401; the real reason is
//     only recorded in the audit log.
//   - Some short-lived anti-abuse state is kept in memory (TOTP replay
//     protection, per-session 2FA failure counters, rate limiters). It is lost
//     on restart, which only re-opens a window of at most a few minutes, and
//     it is per-process: InfraDash runs as a single server process.
package auth
