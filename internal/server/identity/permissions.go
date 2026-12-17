package identity

// PermAll grants every permission (admin role).
const PermAll = "*"

// Permission keys. Every route declares the permission it requires.
const (
	PermOverviewRead      = "overview:read"
	PermAssetsRead        = "assets:read"
	PermAssetsWrite       = "assets:write"
	PermIPAMRead          = "ipam:read"
	PermIPAMWrite         = "ipam:write"
	PermStorageRead       = "storage:read"
	PermStorageWrite      = "storage:write"
	PermMonitoringRead    = "monitoring:read"
	PermMonitoringWrite   = "monitoring:write"
	PermMetricsRead       = "metrics:read"
	PermTopologyRead      = "topology:read"
	PermTopologyWrite     = "topology:write"
	PermAgentsRead        = "agents:read"
	PermAgentsWrite       = "agents:write"
	PermIntegrationsRead  = "integrations:read"
	PermIntegrationsWrite = "integrations:write"
	PermDDoSRead          = "ddos:read"
	PermEnergyRead        = "energy:read"
	PermEnergyWrite       = "energy:write"
	PermUsersRead         = "users:read"
	PermUsersWrite        = "users:write"
	PermAuditRead         = "audit:read"
	PermSettingsRead      = "settings:read"
	PermSettingsWrite     = "settings:write"
)

// PermissionInfo documents a permission for the UI.
type PermissionInfo struct {
	Key         string `json:"key"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

// Catalog lists every grantable permission (excluding "*").
var Catalog = []PermissionInfo{
	{PermOverviewRead, "overview", "View the dashboard and TV overview"},
	{PermAssetsRead, "inventory", "View locations, servers, VMs and containers"},
	{PermAssetsWrite, "inventory", "Create, edit and delete locations and assets"},
	{PermIPAMRead, "network", "View subnets and IP addresses"},
	{PermIPAMWrite, "network", "Manage subnets and IP addresses"},
	{PermMetricsRead, "network", "View metrics and bandwidth"},
	{PermDDoSRead, "network", "View anti-DDoS events and protected IPs"},
	{PermStorageRead, "storage", "View storage pools and backups"},
	{PermStorageWrite, "storage", "Manage storage pools, allocations and backups"},
	{PermMonitoringRead, "monitoring", "View monitors, status history and notification channels"},
	{PermMonitoringWrite, "monitoring", "Manage monitors and notification channels"},
	{PermTopologyRead, "topology", "View the topology graph"},
	{PermTopologyWrite, "topology", "Save topology layouts"},
	{PermEnergyRead, "energy", "View power consumption and electricity costs"},
	{PermEnergyWrite, "energy", "Configure power sources (BMC and PDU credentials) and tariffs"},
	{PermAgentsRead, "agents", "View agents and enrollment tokens"},
	{PermAgentsWrite, "agents", "Enroll, configure and revoke agents"},
	{PermIntegrationsRead, "integrations", "View integrations"},
	{PermIntegrationsWrite, "integrations", "Manage integrations and their credentials"},
	{PermUsersRead, "administration", "View users, roles and API tokens"},
	{PermUsersWrite, "administration", "Manage users, roles and API tokens"},
	{PermAuditRead, "administration", "View the audit log"},
	{PermSettingsRead, "administration", "View instance settings"},
	{PermSettingsWrite, "administration", "Change instance settings"},
}

var validPerms = func() map[string]bool {
	m := map[string]bool{PermAll: true}
	for _, p := range Catalog {
		m[p.Key] = true
	}
	return m
}()

// IsValidPermission reports whether p is a known permission key (or "*").
func IsValidPermission(p string) bool { return validPerms[p] }

// Grants reports whether a permission set grants perm.
func Grants(set []string, perm string) bool {
	for _, x := range set {
		if x == PermAll || x == perm {
			return true
		}
	}
	return false
}

// IsSubset reports whether every permission in sub is granted by set.
// "*" in sub is only granted by "*" in set.
func IsSubset(sub, set []string) bool {
	for _, p := range sub {
		if !Grants(set, p) {
			return false
		}
	}
	return true
}

// Intersect returns the permissions of a that are granted by b (used for API
// tokens: token permissions ∩ owner's current role permissions).
func Intersect(a, b []string) []string {
	out := make([]string, 0, len(a))
	for _, p := range a {
		if p == PermAll {
			if Grants(b, PermAll) {
				return []string{PermAll}
			}
			// expand "*" into what b grants
			out = append(out, b...)
			continue
		}
		if Grants(b, p) {
			out = append(out, p)
		}
	}
	return dedupe(out)
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, p := range in {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}
