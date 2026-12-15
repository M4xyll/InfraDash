package ddos

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseTimestamp(t *testing.T) {
	want := time.Date(2023, 11, 14, 22, 13, 20, 0, time.UTC) // 1700000000
	tests := []struct {
		name  string
		in    any
		want  time.Time
		found bool
		err   bool
	}{
		{"rfc3339 utc", "2023-11-14T22:13:20Z", want, true, false},
		{"rfc3339 offset", "2023-11-14T23:13:20+01:00", want, true, false},
		{"rfc3339 fraction", "2023-11-14T22:13:20.250Z", want.Add(250 * time.Millisecond), true, false},
		{"space separated with zone", "2023-11-14 22:13:20Z", want, true, false},
		{"no zone means utc", "2023-11-14T22:13:20", want, true, false},
		{"unix seconds number", json.Number("1700000000"), want, true, false},
		{"unix seconds float", 1700000000.5, want.Add(500 * time.Millisecond), true, false},
		{"unix seconds string", "1700000000", want, true, false},
		{"unix millis", json.Number("1700000000000"), want, true, false},
		{"unix millis string", "1700000000123", want.Add(123 * time.Millisecond), true, false},
		{"unix micros", json.Number("1700000000000000"), want, true, false},
		{"unix nanos", json.Number("1700000000000000000"), want, true, false},
		{"zero means unset", json.Number("0"), time.Time{}, false, false},
		{"null", nil, time.Time{}, false, false},
		{"empty string", "  ", time.Time{}, false, false},
		{"negative", json.Number("-5"), time.Time{}, false, true},
		{"garbage", "yesterday", time.Time{}, false, true},
		{"bool", true, time.Time{}, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, found, err := parseTimestamp(tc.in)
			if (err != nil) != tc.err {
				t.Fatalf("err = %v, want error %v", err, tc.err)
			}
			if found != tc.found {
				t.Fatalf("found = %v, want %v", found, tc.found)
			}
			if !got.Equal(tc.want) {
				t.Fatalf("time = %v, want %v", got, tc.want)
			}
			if found && got.Location() != time.UTC {
				t.Fatalf("time not in UTC: %v", got.Location())
			}
		})
	}
}

func TestScalarRate(t *testing.T) {
	tests := []struct {
		in   any
		want int64
		nil  bool
		ok   bool
	}{
		{json.Number("1000"), 1000, false, true},
		{json.Number("1.5e9"), 1_500_000_000, false, true},
		{json.Number("9223372036854775807"), 9223372036854775807, false, true},
		{"2500", 2500, false, true},
		{2.6, 3, false, true},
		{nil, 0, true, true},
		{"", 0, true, true},
		{json.Number("-1"), 0, true, false},
		{"fast", 0, true, false},
		{map[string]any{}, 0, true, false},
	}
	for _, tc := range tests {
		got, ok := scalarRate(tc.in)
		if ok != tc.ok || (got == nil) != tc.nil || (got != nil && *got != tc.want) {
			t.Errorf("scalarRate(%#v) = %v, %v", tc.in, got, ok)
		}
	}
}

func TestTruthyAndScalarString(t *testing.T) {
	for _, v := range []any{true, json.Number("1"), "yes", "ACTIVE"} {
		if !truthy(v) {
			t.Errorf("truthy(%#v) = false", v)
		}
	}
	for _, v := range []any{false, json.Number("0"), "", "false", "No", nil, []any{}} {
		if truthy(v) {
			t.Errorf("truthy(%#v) = true", v)
		}
	}
	if s := scalarString(json.Number("12345678901234567890")); s != "12345678901234567890" {
		t.Errorf("scalarString kept %q", s)
	}
	if s := vectorString([]any{"UDP", json.Number("53"), nil, "SYN"}); s != "UDP, 53, SYN" {
		t.Errorf("vectorString = %q", s)
	}
}
