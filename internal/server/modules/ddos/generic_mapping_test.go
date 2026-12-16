package ddos

import (
	"strings"
	"testing"
	"time"
)

func defaultMapping(t *testing.T, items string) genericMapping {
	t.Helper()
	m, err := compileMapping(genericConfig{
		ItemsPath: items, IDField: "id", IPField: "target.ip", StatusField: "state", ActiveValue: "ongoing",
		StartedField: "start", EndedField: "end", VectorField: "vectors", BpsField: "peak.bps", PpsField: "peak.pps",
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestGenericExtract(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	doc := decodeDoc(t, `{"data": {"attacks": [
		{"id": 12345678901234567, "target": {"ip": "203.0.113.7"}, "state": "ONGOING", "start": 1772366400,
		 "vectors": ["UDP", "SYN"], "peak": {"bps": 1.5e9, "pps": "200000"}},
		{"id": "b", "target": {"ip": "203.0.113.8"}, "state": "finished", "start": "2026-03-01T10:00:00Z", "end": "2026-03-01T10:30:00Z"},
		{"id": "c", "target": {"ip": "not-an-ip"}, "state": "ongoing"},
		{"id": "d", "state": "ongoing"},
		"garbage"
	]}}`)
	res, err := defaultMapping(t, "data.attacks").extract(doc, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Events) != 2 || res.Skipped != 3 || res.Truncated {
		t.Fatalf("result = %+v", res)
	}
	a := res.Events[0]
	if a.ExternalID != "12345678901234567" || a.IP != "203.0.113.7" || !a.Active || a.Vector != "UDP, SYN" ||
		a.PeakBps == nil || *a.PeakBps != 1_500_000_000 || a.PeakPps == nil || *a.PeakPps != 200000 ||
		!a.StartedAt.Equal(time.Unix(1772366400, 0)) || a.Details["state"] != "ONGOING" {
		t.Fatalf("first = %+v", a)
	}
	b := res.Events[1]
	if b.Active || !b.EndedAt.Equal(time.Date(2026, 3, 1, 10, 30, 0, 0, time.UTC)) || b.PeakBps != nil {
		t.Fatalf("second = %+v", b)
	}
}

func TestGenericExtractWithoutStatusOrID(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	m, err := compileMapping(genericConfig{IPField: "ip", StartedField: "s", EndedField: "e"})
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeDoc(t, `[
		{"ip": "2001:db8::1", "s": 1772359200000},
		{"ip": "192.0.2.1", "s": 1772359200, "e": 1772362800},
		{"ip": "192.0.2.2", "s": 1772359200, "e": 1772384400},
		{"ip": "192.0.2.3"}
	]`)
	res, err := m.extract(doc, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Events) != 3 || res.Skipped != 1 {
		t.Fatalf("result = %+v", res)
	}
	if e := res.Events[0]; !e.Active || e.ExternalID != "2001:db8::1@1772359200" {
		t.Fatalf("v6 = %+v", e)
	}
	if e := res.Events[1]; e.Active {
		t.Fatalf("ended in the past must be inactive: %+v", e)
	}
	if e := res.Events[2]; !e.Active {
		t.Fatalf("end in the future means still active: %+v", e)
	}
}

func TestGenericTruthyStatus(t *testing.T) {
	m, err := compileMapping(genericConfig{IDField: "id", IPField: "ip", StatusField: "mitigating"})
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeDoc(t, `[{"id":"1","ip":"192.0.2.1","mitigating":true},{"id":"2","ip":"192.0.2.2","mitigating":0}]`)
	res, err := m.extract(doc, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Events[0].Active || res.Events[1].Active {
		t.Fatalf("events = %+v", res.Events)
	}
}

// HolyCloud reports attacked hosts as /32 prefixes and peaks in Gbps/Mbps.
func TestGenericSingleHostPrefixAndUnits(t *testing.T) {
	now := time.Date(2026, 6, 4, 12, 0, 0, 0, time.UTC)
	m, err := compileMapping(genericConfig{
		IPField: "ip", IDField: "uuid_attack", StartedField: "date_attack", EndedField: "finish_date_attack",
		VectorField: "protocols", BpsField: "gbps_attack", BpsUnit: "gbps", PpsField: "pps_attack",
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeDoc(t, `[
		{"ip": "163.5.59.229/32", "uuid_attack": "a", "date_attack": "2026-06-04 11:55:49",
		 "finish_date_attack": "2026-06-04 11:56:49", "protocols": ["tcp"],
		 "gbps_attack": 28.476572, "pps_attack": 2351104},
		{"ip": "163.5.59.0/24", "uuid_attack": "b", "date_attack": "2026-06-04 11:55:49"}
	]`)
	res, err := m.extract(doc, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Events) != 1 || res.Skipped != 1 {
		t.Fatalf("result = %+v", res)
	}
	a := res.Events[0]
	if a.IP != "163.5.59.229" || a.Active || a.ExternalID != "a" {
		t.Fatalf("first = %+v", a)
	}
	if a.Vector != "tcp" {
		t.Fatalf("vector = %q", a.Vector)
	}
	if a.PeakBps == nil || *a.PeakBps != 28_476_572_000 {
		t.Fatalf("PeakBps = %v", a.PeakBps)
	}
	if a.PeakPps == nil || *a.PeakPps != 2_351_104 {
		t.Fatalf("PeakPps = %v", a.PeakPps)
	}
	if a.StartedAt.IsZero() || !a.EndedAt.After(a.StartedAt) {
		t.Fatalf("timestamps = %v -> %v", a.StartedAt, a.EndedAt)
	}
	if _, err := compileMapping(genericConfig{IPField: "ip", IDField: "id", BpsUnit: "tibs"}); err == nil || !strings.Contains(err.Error(), "bps_unit") {
		t.Errorf("bad unit: %v", err)
	}
}

func TestGenericExtractErrors(t *testing.T) {
	m := defaultMapping(t, "data.attacks")
	if _, err := m.extract(decodeDoc(t, `{"data": {}}`), time.Now()); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing path: %v", err)
	}
	if _, err := m.extract(decodeDoc(t, `{"data": {"attacks": {}}}`), time.Now()); err == nil || !strings.Contains(err.Error(), "array") {
		t.Fatalf("not an array: %v", err)
	}
}

func TestGenericExtractTruncates(t *testing.T) {
	var b strings.Builder
	b.WriteString("[")
	for i := 0; i < maxGenericItems+5; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"id":"x","ip":"192.0.2.1"}`)
	}
	b.WriteString("]")
	m, _ := compileMapping(genericConfig{IDField: "id", IPField: "ip"})
	res, err := m.extract(decodeDoc(t, b.String()), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Events) != maxGenericItems {
		t.Fatalf("truncated=%v len=%d", res.Truncated, len(res.Events))
	}
}

func TestCompileMappingErrors(t *testing.T) {
	if _, err := compileMapping(genericConfig{IDField: "id"}); err == nil {
		t.Error("missing ip_field accepted")
	}
	if _, err := compileMapping(genericConfig{IPField: "ip"}); err == nil {
		t.Error("neither id nor start accepted")
	}
	if _, err := compileMapping(genericConfig{IPField: "ip", IDField: "a..b"}); err == nil || !strings.Contains(err.Error(), "id_field") {
		t.Errorf("bad path: %v", err)
	}
}

func TestParseHeaderLines(t *testing.T) {
	h, err := parseHeaderLines("Authorization: Bearer abc:def\r\n\n# comment\nx-api-key:  k1  \nX-Api-Key: k2\n")
	if err != nil {
		t.Fatal(err)
	}
	if h.Get("Authorization") != "Bearer abc:def" || len(h.Values("X-Api-Key")) != 2 {
		t.Fatalf("headers = %v", h)
	}
	for _, bad := range []string{"NoColon", "Bad Name: v", "Host: evil", "Content-Length: 1", "X: a\x00b", ": v"} {
		_, err := parseHeaderLines(bad)
		if err == nil {
			t.Errorf("parseHeaderLines(%q) accepted", bad)
			continue
		}
		if strings.Contains(err.Error(), "evil") || strings.Contains(err.Error(), "a\x00b") {
			t.Errorf("error leaks the value: %v", err)
		}
	}
	if h, err := parseHeaderLines(""); err != nil || len(h) != 0 {
		t.Fatalf("empty: %v %v", h, err)
	}
}

func TestValidateProviderURL(t *testing.T) {
	for _, ok := range []string{"https://api.example.net/x?y=1", "http://10.0.0.5:8080/attacks"} {
		if err := validateProviderURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ftp://x", "https://", "https://user:pw@example.net/", "/relative"} {
		if err := validateProviderURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
