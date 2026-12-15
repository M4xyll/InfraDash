// Command infradash-installer installs, upgrades or removes the InfraDash
// agent on a Linux host, with an animated full-screen UI on capable
// terminals and plain line output otherwise. It accepts exactly the same
// flags as deploy/install.sh. See docs/agent-protocol.md §8.
package main

import (
	"os"

	"github.com/infradash/infradash/internal/installer/cli"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	os.Exit(cli.Main(os.Args[1:], version))
}
