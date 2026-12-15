package steps

import "strings"

// unitTemplate is the systemd unit of agent-protocol.md §7, verbatim except
// for the SupplementaryGroups placeholder (systemd does not allow trailing
// comments, so the documented comment is not reproduced). install.sh and
// deploy/systemd render the same directives (unit_test.go checks it).
//
// ProtectHome=read-only rather than true: the agent lists mounts from the
// host's mount table but statfs()s them in its own namespace, where
// ProtectHome=true hides /home behind a tmpfs, so a separate /home was
// reported with the tmpfs's size. read-only keeps it unwritable; reading is
// still bound by the files' permissions (the agent is an unprivileged user).
const unitTemplate = `[Unit]
Description=InfraDash agent
Documentation=https://github.com/infradash/infradash
After=network-online.target
Wants=network-online.target

[Service]
User=infradash-agent
Group=infradash-agent
SupplementaryGroups={{GROUPS}}
ExecStart=/usr/local/bin/infradash-agent run --config /etc/infradash-agent/agent.yaml
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
# read-only, not true: statfs must see the real /home filesystem (disk sizes)
ProtectHome=read-only
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
ProtectClock=true
ProtectHostname=true
RestrictSUIDSGID=true
RestrictNamespaces=true
LockPersonality=true
MemoryDenyWriteExecute=true
RestrictRealtime=true
SystemCallArchitectures=native
CapabilityBoundingSet=
AmbientCapabilities=
ReadWritePaths=/var/lib/infradash-agent
StateDirectory=infradash-agent
UMask=0077

[Install]
WantedBy=multi-user.target
`

// RenderUnit returns the unit file. dockerGroup is empty unless the user
// opted in to Docker access.
func RenderUnit(dockerGroup string) string {
	return strings.Replace(unitTemplate, "{{GROUPS}}", dockerGroup, 1)
}
