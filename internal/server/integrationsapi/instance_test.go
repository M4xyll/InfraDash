package integrationsapi

import (
	"reflect"
	"testing"
)

func TestInstanceStringList(t *testing.T) {
	want := []string{"a", "b"}
	for name, raw := range map[string]any{
		"stored (JSON array)":  []any{" a ", "", "b", 3.0},
		"validated ([]string)": []string{"a", " ", " b"},
		"text":                 "a,\n b\n",
	} {
		inst := &Instance{Config: map[string]any{"k": raw}}
		if got := inst.StringList("k"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	if got := (&Instance{}).StringList("k"); got != nil {
		t.Errorf("absent key: got %q", got)
	}
}
