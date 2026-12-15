package config

import (
	"fmt"
	"io/fs"
)

// PermissionWarnings explains why a config file mode is unsafe. The expected
// modes are 0600 (written by enroll) or 0640 root:infradash-agent (set by the
// installers): readable by the agent, writable by root only.
func PermissionWarnings(path string, mode fs.FileMode) []string {
	perm := mode.Perm()
	var out []string
	if perm&0o022 != 0 {
		out = append(out, fmt.Sprintf("%s is writable by group or others (mode %04o): anyone able to edit it can redirect the agent; run: chmod 0640 %s", path, perm, path))
	}
	if perm&0o004 != 0 {
		out = append(out, fmt.Sprintf("%s is world-readable (mode %04o) although it contains secrets; run: chmod 0640 %s", path, perm, path))
	}
	return out
}
