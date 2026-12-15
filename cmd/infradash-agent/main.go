// Command infradash-agent is the InfraDash monitoring agent: it enrolls with
// an InfraDash server, then reports host metrics and inventory (interfaces,
// filesystems, Docker containers, Proxmox guests and storage, ZFS pools).
// It runs as an unprivileged systemd service (deploy/systemd).
//
// Build with the release version injected at link time:
//
//	go build -ldflags "-X main.version=1.2.3" ./cmd/infradash-agent
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/infradash/infradash/internal/agent/cli"
)

// version is set at link time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Main(ctx, os.Args[1:], cli.Env{Version: version})
	stop()
	os.Exit(code)
}
