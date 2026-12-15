// Package app wires the InfraDash server together: it builds the shared
// dependencies (database, settings, secrets, event bus, audit, live cache),
// instantiates every module from the registry (modules.go), mounts their
// routes behind the middleware chain (router.go), runs their background
// workers and serves HTTP(S) with graceful shutdown (server.go).
package app
