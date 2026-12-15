package protocol

import "testing"

func TestNamespacedRefScopesHostLocalRefs(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	cases := map[string]string{
		"pve:lab:qemu:101":   "pve:lab:qemu:101",
		"docker:abc":         "agent:" + id + ":docker:abc",
		"zfs:tank":           "agent:" + id + ":zfs:tank",
		"pve:lab:disk:a:b-1": "pve:lab:disk:a:b-1",
	}
	for in, want := range cases {
		if got := NamespacedRef(id, in); got != want {
			t.Errorf("NamespacedRef(%q) = %q, want %q", in, got, want)
		}
	}
}
