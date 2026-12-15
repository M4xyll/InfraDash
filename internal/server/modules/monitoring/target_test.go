package monitoring

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func TestBlockedAddrReason(t *testing.T) {
	blocked := []string{
		"169.254.169.254", "169.254.0.1", "fe80::1", "fd00:ec2::254", "100.100.100.200",
		"0.0.0.0", "::", "224.0.0.1", "239.1.2.3", "ff02::1", "255.255.255.255",
		"::ffff:169.254.169.254", "64:ff9b::a9fe:a9fe", "fe80::1%eth0",
	}
	for _, s := range blocked {
		if blockedAddrReason(netip.MustParseAddr(s)) == "" {
			t.Errorf("%s should be blocked", s)
		}
	}
	allowed := []string{
		"10.0.0.1", "192.168.1.10", "172.16.0.5", "127.0.0.1", "::1", "8.8.8.8",
		"2001:db8::1", "fd00::1", "100.64.0.1", "64:ff9b::808:808",
	}
	for _, s := range allowed {
		if r := blockedAddrReason(netip.MustParseAddr(s)); r != "" {
			t.Errorf("%s should be allowed, got %q", s, r)
		}
	}
}

func TestGuardControl(t *testing.T) {
	if err := guardControl("tcp4", "169.254.169.254:80", nil); err == nil {
		t.Fatal("metadata destination must be refused at dial time")
	}
	if err := guardControl("tcp6", "[fe80::1%eth0]:443", nil); err == nil {
		t.Fatal("link-local destination must be refused")
	}
	if err := guardControl("tcp4", "10.1.2.3:22", nil); err != nil {
		t.Fatalf("private destination refused: %v", err)
	}
	if err := guardControl("tcp4", "garbage", nil); err == nil {
		t.Fatal("unparsable destination must be refused")
	}
}

func TestNormalizeHostTarget(t *testing.T) {
	ok := map[string]string{
		"10.0.0.1":          "10.0.0.1",
		" Host.Example.COM": "host.example.com",
		"router":            "router",
		"nas_01.lan":        "nas_01.lan",
		"2001:db8::1":       "2001:db8::1",
		"::ffff:10.0.0.1":   "10.0.0.1",
		"example.com.":      "example.com.",
		"127.0.0.1":         "127.0.0.1",
	}
	for in, want := range ok {
		got, err := normalizeHostTarget(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "169.254.169.254", "fe80::1", "fe80::1%eth0", "fd00:ec2::254", "100.100.100.200",
		"0.0.0.0", "::", "224.0.0.1", "metadata.google.internal", "METADATA.GOOGLE.INTERNAL.",
		"http://example.com", "example.com:22", "[::1]", "exa mple.com", "-bad.com", "bad-.com",
		"2130706433", "0x7f.1", "169.254.169.254.", "1.2.3.4.", "a..b", strings.Repeat("a", 64) + ".com",
	}
	for _, in := range bad {
		if got, err := normalizeHostTarget(in); err == nil {
			t.Errorf("%q: expected an error, got %q", in, got)
		}
	}
}

func TestValidateHTTPTarget(t *testing.T) {
	ok := []string{
		"http://example.com", "https://example.com/health?x=1", "http://10.0.0.1:8080/",
		"https://[2001:db8::1]:8443/", "http://127.0.0.1:9000", "https://nas.lan/status",
	}
	for _, in := range ok {
		if _, err := validateHTTPTarget(in); err != nil {
			t.Errorf("%q: unexpected error %v", in, err)
		}
	}
	bad := []string{
		"", "example.com", "ftp://example.com", "file:///etc/passwd", "gopher://x",
		"http://user:pass@example.com/", "http://user@example.com/",
		"http://169.254.169.254/latest/meta-data/", "http://[fd00:ec2::254]/",
		"http://100.100.100.200/", "http://[fe80::1%25eth0]/", "http://0.0.0.0/",
		"http://metadata.google.internal/computeMetadata/v1/", "http://2130706433/",
		"http://example.com:0/", "http://example.com:70000/", "http:///nohost", "javascript:alert(1)",
		"https://" + strings.Repeat("a", 2100) + ".com",
	}
	for _, in := range bad {
		if _, err := validateHTTPTarget(in); err == nil {
			t.Errorf("%q: expected an error", in)
		}
	}
}

func intp(v int) *int { return &v }

func TestValidateConfig(t *testing.T) {
	base := func() monitorConfig {
		return (&createMonitorRequest{Name: "web", Type: typeHTTP, Target: "https://example.com"}).toConfig()
	}
	c := base()
	if err := validateConfig(&c); err != nil {
		t.Fatalf("defaults should be valid: %v", err)
	}
	if c.ExpectedStatus != "200-399" || c.IntervalSeconds != 30 || c.TimeoutMS != 5000 || c.FailureThreshold != 3 || !c.VerifyTLS || !c.Enabled {
		t.Fatalf("unexpected defaults %+v", c)
	}

	cases := []struct {
		field string
		edit  func(*monitorConfig)
	}{
		{"name", func(c *monitorConfig) { c.Name = "  " }},
		{"name", func(c *monitorConfig) { c.Name = strings.Repeat("x", 129) }},
		{"name", func(c *monitorConfig) { c.Name = "a\x00b" }},
		{"type", func(c *monitorConfig) { c.Type = "dns" }},
		{"target", func(c *monitorConfig) { c.Target = "http://169.254.169.254/" }},
		{"port", func(c *monitorConfig) { c.Type, c.Target = typeTCP, "10.0.0.1" }},
		{"port", func(c *monitorConfig) { c.Type, c.Target, c.Port = typeTCP, "10.0.0.1", intp(0) }},
		{"port", func(c *monitorConfig) { c.Type, c.Target, c.Port = typeTCP, "10.0.0.1", intp(65536) }},
		{"target", func(c *monitorConfig) { c.Type, c.Target = typeICMP, "https://example.com" }},
		{"interval_seconds", func(c *monitorConfig) { c.IntervalSeconds = 9 }},
		{"interval_seconds", func(c *monitorConfig) { c.IntervalSeconds = 86401 }},
		{"timeout_ms", func(c *monitorConfig) { c.TimeoutMS = 99 }},
		{"timeout_ms", func(c *monitorConfig) { c.TimeoutMS = 60001 }},
		{"timeout_ms", func(c *monitorConfig) { c.IntervalSeconds, c.TimeoutMS = 10, 20000 }},
		{"failure_threshold", func(c *monitorConfig) { c.FailureThreshold = 0 }},
		{"failure_threshold", func(c *monitorConfig) { c.FailureThreshold = 21 }},
		{"http_method", func(c *monitorConfig) { c.HTTPMethod = "DELETE" }},
		{"expected_status", func(c *monitorConfig) { c.ExpectedStatus = "2xx" }},
		{"http_keyword", func(c *monitorConfig) { c.HTTPMethod, c.HTTPKeyword = "HEAD", "ok" }},
		{"http_keyword", func(c *monitorConfig) { c.HTTPKeyword = strings.Repeat("k", 257) }},
		{"asset_id", func(c *monitorConfig) { s := "nope"; c.AssetID = &s }},
	}
	for i, tc := range cases {
		c := base()
		tc.edit(&c)
		err := validateConfig(&c)
		e, ok := httpx.AsError(err)
		if !ok || e.Details[tc.field] == "" {
			t.Errorf("case %d: expected an error on %q, got %v", i, tc.field, err)
		}
	}

	// Normalisation: port dropped for non-tcp types, method upper-cased,
	// expected_status canonicalised, asset id lower-cased.
	c = base()
	c.Port, c.HTTPMethod, c.ExpectedStatus = intp(80), "post", " 200 , 204 "
	id := "6F1C3A52-9D0B-4C33-8A8E-0F3A3C1E2B4D"
	c.AssetID = &id
	if err := validateConfig(&c); err != nil {
		t.Fatal(err)
	}
	if c.Port != nil || c.HTTPMethod != "POST" || c.ExpectedStatus != "200,204" || *c.AssetID != strings.ToLower(id) {
		t.Fatalf("normalisation failed: %+v", c)
	}
	c = base()
	c.Type, c.Target, c.Port = typeTCP, "DB.LAN", intp(5432)
	if err := validateConfig(&c); err != nil || c.Target != "db.lan" || *c.Port != 5432 {
		t.Fatalf("tcp config: %+v %v", c, err)
	}
}
