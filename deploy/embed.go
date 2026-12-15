// Package deploy embeds the deployment assets the server distributes itself.
package deploy

import _ "embed"

// InstallScript is deploy/install.sh, served at /install.sh by the telemetry
// module after the __INFRADASH_SERVER_URL__ placeholder is replaced with the
// server's public URL.
//
//go:embed install.sh
var InstallScript []byte
