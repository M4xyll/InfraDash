package ddos

import (
	"bytes"
	"encoding/json"
	"testing"
)

func decodeDoc(t *testing.T, s string) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDotPathLookup(t *testing.T) {
	doc := decodeDoc(t, `{
		"data": {"attacks": [{"ip": "203.0.113.7", "m": {"bps": 1000}}, {"ip": "203.0.113.8"}]},
		"matrix": [[1, 2], [3, 4]],
		"nul": null,
		"0": "zero-key"
	}`)
	tests := []struct {
		path  string
		want  string // JSON encoding of the result
		found bool
	}{
		{"", "", true},
		{"data.attacks[1].ip", `"203.0.113.8"`, true},
		{"data.attacks.0.ip", `"203.0.113.7"`, true},
		{"data.attacks[0].m.bps", `1000`, true},
		{"matrix[1][0]", `3`, true},
		{"matrix.1.1", `4`, true},
		{"0", `"zero-key"`, true},
		{"data.attacks[2].ip", "", false},
		{"data.missing", "", false},
		{"data.attacks.ip", "", false},
		{"data.attacks[0].ip.deeper", "", false},
		{"nul", "", false},
		{"data[0]", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			p, err := parseDotPath(tc.path)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got, found := p.lookup(doc)
			if found != tc.found {
				t.Fatalf("found = %v, want %v", found, tc.found)
			}
			if !found || tc.want == "" {
				return
			}
			raw, _ := json.Marshal(got)
			if string(raw) != tc.want {
				t.Fatalf("value = %s, want %s", raw, tc.want)
			}
		})
	}
}

func TestDotPathRootArray(t *testing.T) {
	doc := decodeDoc(t, `[{"ip":"192.0.2.1"}]`)
	p, err := parseDotPath("[0].ip")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := p.lookup(doc); !ok || v != "192.0.2.1" {
		t.Fatalf("lookup = %v, %v", v, ok)
	}
}

func TestParseDotPathErrors(t *testing.T) {
	for _, bad := range []string{"a..b", "a.", ".a", "a[", "a[]", "a[x]", "a[-1]", "a[0]b", "a]", "a[0", string(make([]byte, 300))} {
		if _, err := parseDotPath(bad); err == nil {
			t.Errorf("parseDotPath(%q) succeeded, want error", bad)
		}
	}
}
