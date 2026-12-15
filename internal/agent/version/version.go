// Package version describes the running infradash-agent build: its release
// version (injected at link time by cmd/infradash-agent), the protocol version
// it speaks and the Go toolchain/platform it was built for.
package version

import (
	"runtime"
	"strconv"
	"strings"

	"github.com/infradash/infradash/pkg/protocol"
)

// Dev is the version reported by binaries built without -ldflags -X.
const Dev = "dev"

// maxVersionLen bounds the version string: it ends up in HTTP headers, logs
// and the server database.
const maxVersionLen = 64

// Info describes the agent build. Its JSON form is the output of
// "infradash-agent version --json" (agent-protocol.md §7).
type Info struct {
	Version         string `json:"version"`
	ProtocolVersion int    `json:"protocol_version"`
	Go              string `json:"go"`
	OS              string `json:"os"`
	Arch            string `json:"arch"`
}

// New returns the build information for release version v. An empty or
// malformed version (anything but printable ASCII without spaces) is replaced
// by Dev so it can never break an HTTP header.
func New(v string) Info {
	return Info{
		Version:         Sanitize(v),
		ProtocolVersion: protocol.Version,
		Go:              runtime.Version(),
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
	}
}

// UserAgent is the HTTP User-Agent sent by the agent: "infradash-agent/<version>".
func (i Info) UserAgent() string { return "infradash-agent/" + i.Version }

// String renders the human form printed by "infradash-agent version".
func (i Info) String() string {
	return "infradash-agent " + i.Version + " (protocol " + strconv.Itoa(i.ProtocolVersion) + ", " +
		i.Go + ", " + i.OS + "/" + i.Arch + ")"
}

// Sanitize returns v trimmed, with a leading "v" kept as-is, or Dev when v is
// empty, too long or contains characters outside printable ASCII.
func Sanitize(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > maxVersionLen {
		return Dev
	}
	for _, r := range v {
		if r <= ' ' || r > '~' {
			return Dev
		}
	}
	return v
}
