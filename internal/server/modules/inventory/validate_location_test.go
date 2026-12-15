package inventory

import (
	"slices"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func TestValidateLocation(t *testing.T) {
	base := locationFields{Name: "Paris DC", Kind: "datacenter"}
	tests := []struct {
		name    string
		mutate  func(f *locationFields)
		wantErr string
	}{
		{"valid", func(*locationFields) {}, ""},
		{"missing name", func(f *locationFields) { f.Name = "" }, "name"},
		{"name too long", func(f *locationFields) { f.Name = strings.Repeat("n", 129) }, "name"},
		{"missing kind", func(f *locationFields) { f.Kind = "" }, "kind"},
		{"unknown kind", func(f *locationFields) { f.Kind = "garage" }, "kind"},
		{"country ok", func(f *locationFields) { f.CountryCode = "FR" }, ""},
		{"country 3 letters", func(f *locationFields) { f.CountryCode = "FRA" }, "country_code"},
		{"notes multiline ok", func(f *locationFields) { f.Notes = "a\nb" }, ""},
		{"city control char", func(f *locationFields) { f.City = "a\nb" }, "city"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := base
			tt.mutate(&f)
			err := validateLocation(f)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			e, ok := httpx.AsError(err)
			if !ok || e.Details[tt.wantErr] == "" {
				t.Fatalf("expected an error on %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestApplyLocationRequest(t *testing.T) {
	cur := locationFields{Name: "Old", Kind: "homelab", City: "Lyon"}
	name, cc := "  New  ", "fr"
	out := applyLocationRequest(cur, &locationRequest{Name: &name, CountryCode: &cc})
	if out.Name != "New" || out.CountryCode != "FR" || out.City != "Lyon" || out.Kind != "homelab" {
		t.Fatalf("unexpected result %+v", out)
	}
	if got := changedLocationFields(cur, out); !slices.Equal(got, []string{"name", "country_code"}) {
		t.Fatalf("changed fields = %v", got)
	}
}
