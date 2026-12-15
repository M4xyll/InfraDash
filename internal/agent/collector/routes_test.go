package collector

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func openFixture(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestParseIPv4DefaultRoutes(t *testing.T) {
	got, err := ParseIPv4DefaultRoutes(openFixture(t, "proc_net_route.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// blackhole (RTF_REJECT) and down0 (not RTF_UP) are skipped; vmbr0 appears once.
	if want := []string{"vmbr0", "wlan0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseIPv6DefaultRoutes(t *testing.T) {
	got, err := ParseIPv6DefaultRoutes(openFixture(t, "proc_net_ipv6_route.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// The kernel's unreachable default on lo is skipped.
	if want := []string{"eno2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseRoutesMalformed(t *testing.T) {
	in := "garbage\nIface Destination\neth0 00000000 0 zz 0 0 0 00000000\neth1 00000000 0 0003\n"
	got, err := ParseIPv4DefaultRoutes(strings.NewReader(in))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
	got, err = ParseIPv6DefaultRoutes(strings.NewReader("00 00\n" + strings.Repeat("0", 31) + " 00 a b c d e f 0001 eth0\n"))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestDefaultRouteInterfaces(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "net"), 0o755); err != nil {
		t.Fatal(err)
	}
	for src, dst := range map[string]string{"proc_net_route.txt": "net/route", "proc_net_ipv6_route.txt": "net/ipv6_route"} {
		data, err := os.ReadFile(filepath.Join("testdata", src))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dst), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := DefaultRouteInterfaces(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"eno2", "vmbr0", "wlan0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	// IPv6 disabled: the missing table is not an error.
	if err := os.Remove(filepath.Join(root, "net/ipv6_route")); err != nil {
		t.Fatal(err)
	}
	got, err = DefaultRouteInterfaces(root)
	if err != nil || !reflect.DeepEqual(got, []string{"vmbr0", "wlan0"}) {
		t.Fatalf("without ipv6: %v, %v", got, err)
	}
}
