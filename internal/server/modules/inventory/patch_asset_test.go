package inventory

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func decodePatch(t *testing.T, body string) *updateAssetRequest {
	t.Helper()
	var in updateAssetRequest
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return &in
}

func TestApplyAssetPatch(t *testing.T) {
	parent := "3f1c1a52-6f1e-4d7a-9a55-6f0c1b0e8a10"
	cur := assetFields{
		Kind: kindVM, Subtype: "vps", ParentID: &parent, Name: "vm-1", Tags: []string{"prod"},
		CPUCores: ptr(int64(4)), Currency: "EUR", Attributes: map[string]string{"a": "1"},
	}

	t.Run("absent fields unchanged", func(t *testing.T) {
		v := httpx.NewValidator()
		p := applyAssetPatch(v, cur, decodePatch(t, `{}`))
		if !v.Valid() || len(p.Changed) != 0 {
			t.Fatalf("changed=%v errs=%v", p.Changed, v.Err())
		}
	})

	t.Run("same values are not changes", func(t *testing.T) {
		v := httpx.NewValidator()
		p := applyAssetPatch(v, cur, decodePatch(t,
			`{"kind":"vm","name":" vm-1 ","tags":["PROD"],"cpu_cores":4,"currency":"eur","attributes":{"a":"1"},"parent_id":"`+parent+`"}`))
		if !v.Valid() || len(p.Changed) != 0 {
			t.Fatalf("changed=%v errs=%v", p.Changed, v.Err())
		}
	})

	t.Run("null clears nullable fields", func(t *testing.T) {
		v := httpx.NewValidator()
		p := applyAssetPatch(v, cur, decodePatch(t, `{"cpu_cores":null,"monthly_cost_cents":null}`))
		if p.Next.CPUCores != nil || !p.Changed["cpu_cores"] || p.Changed["monthly_cost_cents"] {
			t.Fatalf("next=%+v changed=%v", p.Next, p.Changed)
		}
	})

	t.Run("values are normalised and tracked", func(t *testing.T) {
		v := httpx.NewValidator()
		p := applyAssetPatch(v, cur, decodePatch(t,
			`{"name":"vm-2","tags":["Web","web","db"],"currency":"usd","hostname":"vm2.example.com.","attributes":{}}`))
		if !v.Valid() {
			t.Fatal(v.Err())
		}
		if p.Next.Name != "vm-2" || p.Next.Currency != "USD" || p.Next.Hostname != "vm2.example.com" {
			t.Fatalf("next=%+v", p.Next)
		}
		if !slices.Equal(p.Next.Tags, []string{"web", "db"}) {
			t.Fatalf("tags=%v", p.Next.Tags)
		}
		want := []string{"attributes", "currency", "hostname", "name", "tags"}
		if got := p.changedList(); !slices.Equal(got, want) {
			t.Fatalf("changed=%v want %v", got, want)
		}
	})

	t.Run("kind is immutable", func(t *testing.T) {
		v := httpx.NewValidator()
		applyAssetPatch(v, cur, decodePatch(t, `{"kind":"server"}`))
		if v.Valid() {
			t.Fatal("kind change accepted")
		}
	})

	t.Run("invalid uuid", func(t *testing.T) {
		v := httpx.NewValidator()
		p := applyAssetPatch(v, cur, decodePatch(t, `{"parent_id":"nope","location_id":"x"}`))
		e, _ := httpx.AsError(v.Err())
		if e == nil || e.Details["parent_id"] == "" || e.Details["location_id"] == "" {
			t.Fatalf("errors=%v", v.Err())
		}
		if p.Changed["parent_id"] {
			t.Fatal("invalid parent marked as changed")
		}
	})

	t.Run("invalid tags", func(t *testing.T) {
		v := httpx.NewValidator()
		applyAssetPatch(v, cur, decodePatch(t, `{"tags":["has space"]}`))
		if v.Valid() {
			t.Fatal("invalid tag accepted")
		}
	})
}

func TestFieldsFromCreate(t *testing.T) {
	v := httpx.NewValidator()
	f := fieldsFromCreate(v, &createAssetRequest{Kind: " server ", Name: " a ", Currency: "chf"})
	if !v.Valid() {
		t.Fatal(v.Err())
	}
	if f.Kind != kindServer || f.Name != "a" || f.Currency != "CHF" || f.Tags == nil || f.Attributes == nil {
		t.Fatalf("unexpected %+v", f)
	}
	v = httpx.NewValidator()
	fieldsFromCreate(v, &createAssetRequest{Name: "a"})
	if e, _ := httpx.AsError(v.Err()); e == nil || e.Details["kind"] != "is required" {
		t.Fatalf("missing kind not reported: %v", v.Err())
	}
}

func TestCheckDiscoveryOwned(t *testing.T) {
	ref := "pve:standalone-pve1:qemu:100"
	guest := &assetState{Source: "proxmox", ExternalRef: &ref, Fields: assetFields{Kind: kindVM, Hostname: "guest"}}
	enrolledVM := &assetState{Source: "agent", Fields: assetFields{Kind: kindVM}}
	manual := &assetState{Source: sourceManual, Fields: assetFields{Kind: kindServer, Hostname: "h"}}

	tests := []struct {
		name    string
		st      *assetState
		changed []string
		denied  []string
	}{
		{"manual asset is free", manual, []string{"os", "hostname", "parent_id", "cpu_cores"}, nil},
		{"user fields stay editable", guest, []string{"name", "description", "tags", "attributes", "maintenance",
			"management_url", "monthly_cost_cents", "currency", "bandwidth_capacity_mbps", "provider"}, nil},
		{"runtime fields are read-only", guest, []string{"os", "cpu_model", "cpu_cores", "memory_bytes", "disk_bytes",
			"hypervisor", "image"}, []string{"os", "cpu_model", "cpu_cores", "memory_bytes", "disk_bytes", "hypervisor", "image"}},
		{"discovered hostname is read-only", guest, []string{"hostname"}, []string{"hostname"}},
		{"guest placement is read-only", guest, []string{"parent_id", "subtype"}, []string{"parent_id", "subtype"}},
		{"enrolled vm may move", enrolledVM, []string{"parent_id", "hostname"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changed := map[string]bool{}
			for _, f := range tt.changed {
				changed[f] = true
			}
			v := httpx.NewValidator()
			checkDiscoveryOwned(v, tt.st, changed)
			var got []string
			if e, ok := httpx.AsError(v.Err()); ok {
				for f, msg := range e.Details {
					if msg != msgDiscoveryOwned {
						t.Fatalf("message %q", msg)
					}
					got = append(got, f)
				}
			}
			slices.Sort(got)
			want := slices.Clone(tt.denied)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("denied %v, want %v", got, want)
			}
		})
	}
}
