package ipam

import (
	"encoding/binary"
	"fmt"
	"math/big"
	"net/netip"
	"testing"
)

func mustPrefix(t *testing.T, s string) netip.Prefix {
	t.Helper()
	p, err := parsePrefix(s)
	if err != nil {
		t.Fatalf("parsePrefix(%q): %v", s, err)
	}
	return p
}

func mustAddr(t *testing.T, s string) netip.Addr {
	t.Helper()
	a, err := parseAddr(s)
	if err != nil {
		t.Fatalf("parseAddr(%q): %v", s, err)
	}
	return a
}

func TestParsePrefix(t *testing.T) {
	ok := map[string]string{
		"10.0.0.0/24":          "10.0.0.0/24",
		" 10.0.0.7/24 ":        "10.0.0.0/24",
		"192.168.1.129/25":     "192.168.1.128/25",
		"10.1.2.3/8":           "10.0.0.0/8",
		"10.1.2.3/32":          "10.1.2.3/32",
		"2001:DB8::1/32":       "2001:db8::/32",
		"2001:db8:0:0:1::/64":  "2001:db8::/64",
		"2001:db8::1/128":      "2001:db8::1/128",
		"::ffff:10.0.0.0/120":  "10.0.0.0/24",
		"::ffff:10.0.0.9/128":  "10.0.0.9/32",
		"::ffff:0:0/96":        "0.0.0.0/0",
		"2001:db8::ffff:0/112": "2001:db8::ffff:0/112",
	}
	for in, want := range ok {
		p, err := parsePrefix(in)
		if err != nil {
			t.Errorf("parsePrefix(%q): unexpected error %v", in, err)
			continue
		}
		if p.String() != want {
			t.Errorf("parsePrefix(%q) = %s, want %s", in, p, want)
		}
	}
	for _, in := range []string{"", "10.0.0.1", "10.0.0.0/33", "10.0.0/24", "fe80::1%eth0/64", "2001:db8::/129", "abc", "10.0.0.0/-1", "10.0.0.0/ 24"} {
		if _, err := parsePrefix(in); err == nil {
			t.Errorf("parsePrefix(%q): expected an error", in)
		}
	}
}

func TestParseAddr(t *testing.T) {
	ok := map[string]string{
		"10.0.0.1":         "10.0.0.1",
		" 10.0.0.1 ":       "10.0.0.1",
		"::ffff:10.0.0.1":  "10.0.0.1",
		"2001:DB8::0001":   "2001:db8::1",
		"2001:db8:0:0::ff": "2001:db8::ff",
		"::":               "::",
	}
	for in, want := range ok {
		a, err := parseAddr(in)
		if err != nil || a.String() != want {
			t.Errorf("parseAddr(%q) = %v, %v; want %s", in, a, err, want)
		}
	}
	for _, in := range []string{"", "10.0.0.1/32", "10.0.0.256", "fe80::1%eth0", "host.example", "1.2.3"} {
		if _, err := parseAddr(in); err == nil {
			t.Errorf("parseAddr(%q): expected an error", in)
		}
	}
}

func TestFormatAddrText(t *testing.T) {
	cases := map[string]string{
		"10.0.0.1":           "10.0.0.1",
		"10.0.0.1/32":        "10.0.0.1",
		"2001:db8::1/128":    "2001:db8::1",
		"2001:0db8:0:0::1":   "2001:db8::1",
		"not an address/xyz": "not an address/xyz",
	}
	for in, want := range cases {
		if got := formatAddrText(in); got != want {
			t.Errorf("formatAddrText(%q) = %q, want %q", in, got, want)
		}
	}
}

// v4 converts an IPv4 address to its integer value (independent oracle).
func v4(a netip.Addr) uint32 { b := a.As4(); return binary.BigEndian.Uint32(b[:]) }

func fromV4(n uint32) netip.Addr {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], n)
	return netip.AddrFrom4(b)
}

func TestUsableRangeIPv4AllPrefixLengths(t *testing.T) {
	base := mustAddr(t, "172.31.255.255")
	for bits := minBitsV4; bits <= 32; bits++ {
		t.Run(fmt.Sprintf("/%d", bits), func(t *testing.T) {
			p := netip.PrefixFrom(base, bits).Masked()
			size := uint64(1) << (32 - bits)
			if got := prefixSize(p); got.Uint64() != size {
				t.Fatalf("size = %s, want %d", got, size)
			}
			network := v4(p.Addr())
			broadcast := network + uint32(size-1)
			if got := lastAddr(p); got != fromV4(broadcast) {
				t.Fatalf("lastAddr = %s, want %s", got, fromV4(broadcast))
			}
			r := usableRange(p)
			var wantFirst, wantLast uint32
			var wantCount uint64
			switch bits {
			case 32:
				wantFirst, wantLast, wantCount = network, network, 1
			case 31:
				wantFirst, wantLast, wantCount = network, broadcast, 2
			default:
				wantFirst, wantLast, wantCount = network+1, broadcast-1, size-2
			}
			if r.First != fromV4(wantFirst) || r.Last != fromV4(wantLast) || r.Count.Uint64() != wantCount {
				t.Fatalf("usableRange = [%s, %s] x%s, want [%s, %s] x%d",
					r.First, r.Last, r.Count, fromV4(wantFirst), fromV4(wantLast), wantCount)
			}
			// Count must equal the inclusive distance between first and last.
			span := new(big.Int).Add(addrOffset(r.First, r.Last), big.NewInt(1))
			if span.Cmp(r.Count) != 0 {
				t.Fatalf("count %s does not match the range span %s", r.Count, span)
			}
			if got := excludesNetwork(p); got != (bits <= 30) {
				t.Fatalf("excludesNetwork = %v", got)
			}
			if got := excludesBroadcast(p); got != (bits <= 30) {
				t.Fatalf("excludesBroadcast = %v", got)
			}
			if !r.contains(r.First) || !r.contains(r.Last) {
				t.Fatal("range must contain its bounds")
			}
			if bits <= 30 && (r.contains(p.Addr()) || r.contains(fromV4(broadcast))) {
				t.Fatal("network/broadcast must not be usable")
			}
		})
	}
}

// v6Oracle computes network, last and size of a v6 prefix with big ints.
func v6Oracle(p netip.Prefix) (network, last, size *big.Int) {
	b := p.Masked().Addr().As16()
	network = new(big.Int).SetBytes(b[:])
	size = new(big.Int).Lsh(big.NewInt(1), uint(128-p.Bits()))
	last = new(big.Int).Sub(new(big.Int).Add(network, size), big.NewInt(1))
	return network, last, size
}

func TestUsableRangeIPv6AllPrefixLengths(t *testing.T) {
	base := mustAddr(t, "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff")
	for bits := minBitsV6; bits <= 128; bits++ {
		t.Run(fmt.Sprintf("/%d", bits), func(t *testing.T) {
			p := netip.PrefixFrom(base, bits).Masked()
			network, last, size := v6Oracle(p)
			if got := prefixSize(p); got.Cmp(size) != 0 {
				t.Fatalf("size = %s, want %s", got, size)
			}
			if got := addrToInt(lastAddr(p)); got.Cmp(last) != 0 {
				t.Fatalf("lastAddr = %s", lastAddr(p))
			}
			r := usableRange(p)
			wantFirst, wantCount := new(big.Int).Set(network), new(big.Int).Set(size)
			switch bits {
			case 128, 127:
			default:
				wantFirst.Add(wantFirst, big.NewInt(1))
				wantCount.Sub(wantCount, big.NewInt(1))
			}
			if addrToInt(r.First).Cmp(wantFirst) != 0 || addrToInt(r.Last).Cmp(last) != 0 || r.Count.Cmp(wantCount) != 0 {
				t.Fatalf("usableRange = [%s, %s] x%s", r.First, r.Last, r.Count)
			}
			span := new(big.Int).Add(addrOffset(r.First, r.Last), big.NewInt(1))
			if span.Cmp(r.Count) != 0 {
				t.Fatalf("count %s does not match the range span %s", r.Count, span)
			}
			if excludesBroadcast(p) {
				t.Fatal("IPv6 has no broadcast address")
			}
			if got := excludesNetwork(p); got != (bits <= 126) {
				t.Fatalf("excludesNetwork = %v", got)
			}
		})
	}
}

func TestPrefixSizeDecimalStrings(t *testing.T) {
	cases := map[string]string{
		"10.0.0.0/8":      "16777216",
		"192.168.0.0/24":  "256",
		"192.168.0.0/32":  "1",
		"2001:db8::/32":   "79228162514264337593543950336",
		"2001:db8::/48":   "1208925819614629174706176",
		"2001:db8::/64":   "18446744073709551616",
		"2001:db8::/127":  "2",
		"2001:db8::1/128": "1",
	}
	for in, want := range cases {
		if got := prefixSize(mustPrefix(t, in)).String(); got != want {
			t.Errorf("prefixSize(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestNthAddr(t *testing.T) {
	cases := []struct {
		prefix string
		n      *big.Int
		want   string // "" = out of range
	}{
		{"10.0.0.0/24", big.NewInt(0), "10.0.0.0"},
		{"10.0.0.0/24", big.NewInt(1), "10.0.0.1"},
		{"10.0.0.0/24", big.NewInt(255), "10.0.0.255"},
		{"10.0.0.0/24", big.NewInt(256), ""},
		{"10.0.0.0/24", big.NewInt(-1), ""},
		{"10.0.0.0/8", big.NewInt(16777215), "10.255.255.255"},
		{"10.0.0.0/8", big.NewInt(65536 + 257), "10.1.1.1"},
		{"10.0.0.5/32", big.NewInt(0), "10.0.0.5"},
		{"10.0.0.5/32", big.NewInt(1), ""},
		{"2001:db8::/64", big.NewInt(1), "2001:db8::1"},
		{"2001:db8::/64", new(big.Int).Lsh(big.NewInt(1), 32), "2001:db8::1:0:0"},
		{"2001:db8::/64", new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 64), big.NewInt(1)), "2001:db8::ffff:ffff:ffff:ffff"},
		{"2001:db8::/64", new(big.Int).Lsh(big.NewInt(1), 64), ""},
		{"2001:db8::/32", new(big.Int).Lsh(big.NewInt(1), 95), "2001:db8:8000::"},
	}
	for _, c := range cases {
		got, ok := nthAddr(mustPrefix(t, c.prefix), c.n)
		if c.want == "" {
			if ok {
				t.Errorf("nthAddr(%s, %s) = %s, want out of range", c.prefix, c.n, got)
			}
			continue
		}
		if !ok || got.String() != c.want {
			t.Errorf("nthAddr(%s, %s) = %s, %v; want %s", c.prefix, c.n, got, ok, c.want)
		}
	}
}

func TestIntToAddrBounds(t *testing.T) {
	if _, ok := intToAddr(big.NewInt(-1), false); ok {
		t.Error("negative value accepted")
	}
	if _, ok := intToAddr(new(big.Int).Lsh(big.NewInt(1), 32), false); ok {
		t.Error("2^32 accepted as IPv4")
	}
	if a, ok := intToAddr(new(big.Int).Lsh(big.NewInt(1), 32), true); !ok || a.String() != "::1:0:0" {
		t.Errorf("2^32 as IPv6 = %s, %v", a, ok)
	}
	if _, ok := intToAddr(new(big.Int).Lsh(big.NewInt(1), 128), true); ok {
		t.Error("2^128 accepted as IPv6")
	}
	max4, _ := intToAddr(big.NewInt(0xFFFFFFFF), false)
	if max4.String() != "255.255.255.255" {
		t.Errorf("max IPv4 = %s", max4)
	}
}

func TestAddrOffset(t *testing.T) {
	if got := addrOffset(mustAddr(t, "10.0.0.10"), mustAddr(t, "10.0.1.0")); got.Int64() != 246 {
		t.Errorf("offset = %s, want 246", got)
	}
	if got := addrOffset(mustAddr(t, "10.0.1.0"), mustAddr(t, "10.0.0.10")); got.Int64() != -246 {
		t.Errorf("offset = %s, want -246", got)
	}
	want, _ := new(big.Int).SetString("18446744073709551615", 10)
	if got := addrOffset(mustAddr(t, "2001:db8::"), mustAddr(t, "2001:db8::ffff:ffff:ffff:ffff")); got.Cmp(want) != 0 {
		t.Errorf("v6 offset = %s", got)
	}
}

func TestHostRangeContainsFamilies(t *testing.T) {
	r := usableRange(mustPrefix(t, "10.0.0.0/24"))
	for in, want := range map[string]bool{
		"10.0.0.0": false, "10.0.0.1": true, "10.0.0.254": true, "10.0.0.255": false,
		"10.0.1.1": false, "::ffff:a00:1": true, "::a00:1": false, "2001:db8::1": false,
	} {
		if got := r.contains(mustAddr(t, in)); got != want {
			t.Errorf("contains(%s) = %v, want %v", in, got, want)
		}
	}
}

func TestMinBits(t *testing.T) {
	if minBits(mustPrefix(t, "10.0.0.0/24")) != 8 || minBits(mustPrefix(t, "2001:db8::/64")) != 32 {
		t.Fatal("unexpected minimum prefix lengths")
	}
	if ipVersion(mustAddr(t, "10.0.0.1")) != 4 || ipVersion(mustAddr(t, "::1")) != 6 {
		t.Fatal("unexpected ip versions")
	}
}
