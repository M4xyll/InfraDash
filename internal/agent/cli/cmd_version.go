package cli

import (
	"encoding/json"
	"fmt"

	"github.com/infradash/infradash/internal/agent/version"
)

// cmdVersion implements "infradash-agent version [--json]".
func cmdVersion(args []string, env Env) int {
	fs := newFlagSet("version", "[--json]", env.Stderr)
	asJSON := fs.Bool("json", false, "print {version, protocol_version, go, os, arch} as JSON")
	if code := parseFlags(fs, args, env.Stderr); code >= 0 {
		return code
	}
	info := version.New(env.Version)
	if *asJSON {
		data, _ := json.Marshal(info)
		fmt.Fprintln(env.Stdout, string(data))
		return ExitOK
	}
	fmt.Fprintln(env.Stdout, info.String())
	return ExitOK
}
