package monitoring

import "testing"

func TestParseExpectedStatus(t *testing.T) {
	valid := []struct {
		in, canonical string
		match         []int
		noMatch       []int
	}{
		{"200", "200", []int{200}, []int{201, 199, 404}},
		{"200-299", "200-299", []int{200, 250, 299}, []int{199, 300}},
		{"200,204,301-302", "200,204,301-302", []int{200, 204, 301, 302}, []int{201, 303, 500}},
		{" 200 , 301 - 302 ", "200,301-302", []int{200, 301, 302}, []int{303}},
		{"200-399", "200-399", []int{200, 302, 399}, []int{400, 199}},
		{"100-599", "100-599", []int{100, 599}, []int{99, 600}},
		{"404-404", "404", []int{404}, []int{403}},
	}
	for _, tc := range valid {
		set, err := parseExpectedStatus(tc.in)
		if err != nil {
			t.Fatalf("%q: unexpected error %v", tc.in, err)
		}
		if got := set.String(); got != tc.canonical {
			t.Errorf("%q: canonical %q, want %q", tc.in, got, tc.canonical)
		}
		for _, c := range tc.match {
			if !set.Contains(c) {
				t.Errorf("%q should match %d", tc.in, c)
			}
		}
		for _, c := range tc.noMatch {
			if set.Contains(c) {
				t.Errorf("%q should not match %d", tc.in, c)
			}
		}
	}

	invalid := []string{
		"", "   ", "abc", "20", "2000", "099", "600", "200-", "-200", "300-200",
		"200,,204", "200,", ",200", "200-299-300", "2xx", "200;204", "+200", "1e2",
		"200,201,202,203,204,205,206,207,208,209,210,211,212,213,214,215,216,217,218,219,220,221,222,223,224,225,226,227,228,229,230,231,232",
	}
	for _, in := range invalid {
		if _, err := parseExpectedStatus(in); err == nil {
			t.Errorf("%q: expected an error", in)
		}
	}
}
