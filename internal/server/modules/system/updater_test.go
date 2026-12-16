package system

import "testing"

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"3.2.0", "3.1.0", 1},
		{"3.1.0", "3.2.0", -1},
		{"3.1.0", "3.1.0", 0},
		{"3.1", "3.1.0", 0},    // unknown shapes compare equal
		{"abc", "3.1.0", -1},   // non-numeric parse as 0; callers pre-validate via versionRE
		{"3.10.0", "3.9.0", 1}, // numeric, not lexicographic
		{"3.1.1", "3.1.0", 1},
		{"4.0.0", "3.99.99", 1},
		{"3.2.0-rc.1", "3.2.0", -1}, // pre-release < release
		{"3.2.0", "3.2.0-rc.1", 1},
		{"3.2.0-rc.1", "3.2.0-rc.2", -1},
		{"3.2.0-rc.2", "3.2.0-rc.10", -1},
		{"3.2.0-alpha", "3.2.0-beta", -1}, // non-numeric segments: lexicographic
		{"0.0.1", "0.0.1", 0},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestVersionRE(t *testing.T) {
	valid := []string{"3.2.0", "v3.2.0", "0.0.1", "10.20.30", "3.2.0-rc.1", "3.2.0+build.5"}
	invalid := []string{"", "3", "3.2", "v", "3.2.0.1", "latest", "3.2.0-", "three.2.0", "v3.2.0 ", "3..0"}
	for _, v := range valid {
		if !versionRE.MatchString(v) {
			t.Errorf("versionRE should match %q", v)
		}
	}
	for _, v := range invalid {
		if versionRE.MatchString(v) {
			t.Errorf("versionRE should not match %q", v)
		}
	}
}
