package inventory

import "github.com/infradash/infradash/internal/server/httpx"

// msgDiscoveryOwned is the validation message of read-only discovered fields.
const msgDiscoveryOwned = "is managed by discovery"

// discoveryOwnedFields are the runtime fields that reconciliation
// (docs/agent-protocol.md §6) overwrites on every inventory of a discovered
// asset: a user edit would silently vanish, so it is refused instead. kind,
// source, external_ref and discovered_state are not part of the request at
// all.
var discoveryOwnedFields = []string{"os", "cpu_model", "cpu_cores", "memory_bytes", "disk_bytes", "hypervisor", "image"}

// checkDiscoveryOwned records an error for every changed field that
// discovery owns on st. User fields (name, description, tags, location,
// attributes, bandwidth capacity, maintenance, management URL, costs,
// provider) stay editable.
func checkDiscoveryOwned(v *httpx.Validator, st *assetState, changed map[string]bool) {
	if !st.discovered() {
		return
	}
	for _, f := range discoveryOwnedFields {
		if changed[f] {
			v.Add(f, msgDiscoveryOwned)
		}
	}
	// Discovery fills the host name only while it is empty, so a user may
	// provide one but not replace the discovered one.
	if changed["hostname"] && st.Fields.Hostname != "" {
		v.Add("hostname", msgDiscoveryOwned)
	}
	// Guests and containers are attached (and typed) by the host reporting
	// them; moving them would be reverted by the next inventory.
	if st.discoveredChild() {
		if changed["parent_id"] {
			v.Add("parent_id", msgDiscoveryOwned)
		}
		if changed["subtype"] {
			v.Add("subtype", msgDiscoveryOwned)
		}
	}
}
