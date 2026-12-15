// Package seed builds and applies the InfraDash demo dataset used by the
// infradash-seed command (docs/demo.md).
//
// The work is split in three layers:
//
//   - plan_*.go: a pure, deterministic description of the dataset (sites,
//     servers, VMs, containers, IPAM, storage, backups, monitors, attacks)
//     derived from a seed and a size. Same seed and size, same plan.
//   - profile.go, history_*.go, agent{inv,report}.go, ddos_events.go,
//     layout.go: pure generators built from a plan (metric curves, monitor
//     results and status transitions, agent payloads, attack notifications,
//     topology positions). Values are functions of time, so the history
//     backfill and live mode draw the same curves.
//   - apply_*.go, backfill*.go, live.go, simulator.go, reset.go: the side
//     effects. Everything that has a public API goes through it (REST API
//     for users, inventory, IPAM, storage, monitors, integrations; the agent
//     API for enrolled fake agents; the signed DDoS webhook for attacks).
//     Direct SQL is only used for history no API can create (metric samples
//     and rollups, monitor results, status history, agents last seen long
//     ago, creation dates) and the current states that history leads to.
package seed
