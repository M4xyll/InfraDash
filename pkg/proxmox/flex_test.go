package proxmox

import (
	"encoding/json"
	"math"
	"testing"
)

func TestFlexNumbers(t *testing.T) {
	tests := []struct {
		in   string
		u    uint64
		i    int64
		f    float64
		bool bool
	}{
		{`4096`, 4096, 4096, 4096, true},
		{`"4096"`, 4096, 4096, 4096, true},
		{`" 12 "`, 12, 12, 12, true},
		{`1.75`, 1, 1, 1.75, true},
		{`"0.5"`, 0, 0, 0.5, true},
		{`1e3`, 1000, 1000, 1000, true},
		{`-5`, 0, -5, -5, true},
		{`0`, 0, 0, 0, false},
		{`"0"`, 0, 0, 0, false},
		{`true`, 1, 1, 1, true},
		{`false`, 0, 0, 0, false},
		{`null`, 0, 0, 0, false},
		{`""`, 0, 0, 0, false},
		{`"abc"`, 0, 0, 0, false},
		{`"NaN"`, 0, 0, 0, false},
		{`{"a":1}`, 0, 0, 0, false},
		{`[1]`, 0, 0, 0, false},
		{`1e30`, math.MaxUint64, math.MaxInt64, 1e30, true},
	}
	for _, tt := range tests {
		var u flexUint
		var i flexInt
		var f flexFloat
		var b flexBool
		for _, target := range []any{&u, &i, &f, &b} {
			if err := json.Unmarshal([]byte(tt.in), target); err != nil {
				t.Fatalf("Unmarshal(%s) into %T: %v", tt.in, target, err)
			}
		}
		if uint64(u) != tt.u || int64(i) != tt.i || float64(f) != tt.f {
			t.Errorf("%s: uint=%d int=%d float=%v, want %d %d %v", tt.in, u, i, f, tt.u, tt.i, tt.f)
		}
		if bool(b) != tt.bool {
			t.Errorf("%s: bool=%v, want %v", tt.in, b, tt.bool)
		}
	}
}

func TestFlexBoolStrings(t *testing.T) {
	for in, want := range map[string]bool{
		`"1"`: true, `"true"`: true, `"yes"`: true, `"on"`: true, `"ON"`: true,
		`"0"`: false, `"false"`: false, `"no"`: false, `"off"`: false, `""`: false, `"2"`: true, `"junk"`: false,
	} {
		var b flexBool
		if err := json.Unmarshal([]byte(in), &b); err != nil {
			t.Fatal(err)
		}
		if bool(b) != want {
			t.Errorf("flexBool(%s) = %v, want %v", in, b, want)
		}
	}
}

func TestFlexString(t *testing.T) {
	for in, want := range map[string]string{
		`"web-01"`: "web-01", `123`: "123", `1.5`: "1.5", `true`: "true", `null`: "", `{"x":1}`: "", `[]`: "",
	} {
		var s flexString
		if err := json.Unmarshal([]byte(in), &s); err != nil {
			t.Fatal(err)
		}
		if string(s) != want {
			t.Errorf("flexString(%s) = %q, want %q", in, s, want)
		}
	}
}

func TestFlexInStructDoesNotFailWholeDecode(t *testing.T) {
	var r wireResource
	in := `{"vmid":"105","maxcpu":"0.5","mem":"oops","template":"1","tags":42,"name":7,"shared":"0"}`
	if err := json.Unmarshal([]byte(in), &r); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	res := r.toResource()
	if res.VMID != 105 || res.MaxCPU != 0.5 || res.Mem != 0 || !res.Template || res.Name != "7" || res.Shared {
		t.Errorf("resource = %+v", res)
	}
	if len(res.Tags) != 1 || res.Tags[0] != "42" {
		t.Errorf("tags = %v", res.Tags)
	}
}
