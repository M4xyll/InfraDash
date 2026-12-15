// Package steps is the UI-agnostic installation engine shared by the premium
// TUI installer and the plain line-based renderer.
//
// The engine executes an ordered list of [Step]s (see docs/agent-protocol.md
// §8) and reports everything it does as a stream of [Event]s. It never prints
// anything itself, never prompts, and performs every side effect through the
// injectable [System] (filesystem root, command runner, HTTP transport and
// clock) so the whole flow can be unit-tested unprivileged in a temporary
// directory and replayed by the --demo mode.
//
// Security rules enforced here:
//   - secrets (enrollment token, Proxmox token secret) are only ever passed to
//     child processes through environment variables, never through argv, and
//     every log line goes through a [Redactor] before reaching a sink;
//   - downloaded binaries are verified against checksums.txt with a
//     constant-time SHA-256 comparison before being atomically installed;
//   - plain HTTP is refused unless explicitly allowed, and the server
//     certificate can be pinned by fingerprint.
package steps
