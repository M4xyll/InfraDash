package discovery

import (
	"math"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"  web-01  ", 128, "web-01"},
		{"a\x00b", 128, "ab"},
		{"bad\xffutf8", 128, "badutf8"},
		{strings.Repeat("é", 200), 128, strings.Repeat("é", 128)},
		{"", 10, ""},
	}
	for _, c := range cases {
		if got := clean(c.in, c.max); got != c.want {
			t.Errorf("clean(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}

func TestNumericHelpers(t *testing.T) {
	if got := i64(math.MaxUint64); got != math.MaxInt64 {
		t.Errorf("i64 saturation = %d", got)
	}
	if optI64(0) != nil || *optI64(42) != 42 {
		t.Error("optI64")
	}
	if optInt(0) != nil || optInt(-3) != nil || *optInt(8) != 8 || *optInt(math.MaxInt64) != math.MaxInt32 {
		t.Error("optInt")
	}
	if finite(math.NaN()) != nil || finite(math.Inf(1)) != nil || *finite(-1) != 0 || *finite(250) != 250 {
		t.Error("finite")
	}
}

func TestMergeRules(t *testing.T) {
	if got := mergeStr("user", "agent", false); got != "user" {
		t.Errorf("manual non-empty overwritten: %q", got)
	}
	if got := mergeStr("", "agent", false); got != "agent" {
		t.Errorf("manual empty not filled: %q", got)
	}
	if got := mergeStr("old", "new", true); got != "new" {
		t.Errorf("discovered not overwritten: %q", got)
	}
	if got := mergeStr("old", "", true); got != "old" {
		t.Errorf("unknown value erased: %q", got)
	}
	one, two := 1, 2
	if got := mergePtr(&one, &two, false); *got != 1 {
		t.Error("manual pointer overwritten")
	}
	if got := mergePtr(nil, &two, false); *got != 2 {
		t.Error("manual nil pointer not filled")
	}
	if got := mergePtr(&one, nil, true); *got != 1 {
		t.Error("nil reported erased value")
	}
	if !eqPtr[int](nil, nil) || eqPtr(&one, nil) || !eqPtr(&one, &one) || eqPtr(&one, &two) {
		t.Error("eqPtr")
	}
}

func TestJSONParamNeverNull(t *testing.T) {
	got, err := jsonParam[ipRow](nil)
	if err != nil || got != "[]" {
		t.Fatalf("jsonParam(nil) = %q, %v", got, err)
	}
}
