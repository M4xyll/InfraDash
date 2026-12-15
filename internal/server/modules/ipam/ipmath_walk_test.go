package ipam

import (
	"fmt"
	"net/netip"
	"testing"
)

func addrs(t *testing.T, in ...string) []netip.Addr {
	out := make([]netip.Addr, 0, len(in))
	for _, s := range in {
		out = append(out, mustAddr(t, s))
	}
	return out
}

func strs(in []netip.Addr) []string {
	out := make([]string, 0, len(in))
	for _, a := range in {
		out = append(out, a.String())
	}
	return out
}

func TestFirstFree(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		limit  int
		taken  []string
		skip   []string
		want   []string
	}{
		{"empty /24", "10.0.0.0/24", 3, nil, nil, []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"}},
		{"gaps", "10.0.0.0/24", 4, []string{"10.0.0.1", "10.0.0.2", "10.0.0.4", "10.0.0.7"}, nil,
			[]string{"10.0.0.3", "10.0.0.5", "10.0.0.6", "10.0.0.8"}},
		{"gateway skipped", "10.0.0.0/24", 2, nil, []string{"10.0.0.1"}, []string{"10.0.0.2", "10.0.0.3"}},
		{"gateway recorded too", "10.0.0.0/24", 1, []string{"10.0.0.1"}, []string{"10.0.0.1"}, []string{"10.0.0.2"}},
		{"taken outside range ignored", "10.0.0.0/24", 2, []string{"9.255.255.255", "10.0.0.0", "10.0.0.1"}, nil,
			[]string{"10.0.0.2", "10.0.0.3"}},
		{"near full", "10.0.0.0/29", 10, []string{"10.0.0.1", "10.0.0.2", "10.0.0.3", "10.0.0.5", "10.0.0.6"}, nil,
			[]string{"10.0.0.4"}},
		{"full", "10.0.0.0/30", 5, []string{"10.0.0.1"}, []string{"10.0.0.2"}, []string{}},
		{"broadcast never offered", "10.0.0.0/30", 5, nil, nil, []string{"10.0.0.1", "10.0.0.2"}},
		{"/31 both", "10.0.0.0/31", 5, nil, nil, []string{"10.0.0.0", "10.0.0.1"}},
		{"/32 single", "10.0.0.9/32", 5, nil, nil, []string{"10.0.0.9"}},
		{"/32 taken", "10.0.0.9/32", 5, []string{"10.0.0.9"}, nil, []string{}},
		{"limit beyond usable", "10.0.0.0/29", 100, nil, nil,
			[]string{"10.0.0.1", "10.0.0.2", "10.0.0.3", "10.0.0.4", "10.0.0.5", "10.0.0.6"}},
		{"v6 skips subnet-router anycast", "2001:db8::/64", 3, []string{"2001:db8::2"}, []string{"2001:db8::1"},
			[]string{"2001:db8::3", "2001:db8::4", "2001:db8::5"}},
		{"v6 /127 both", "2001:db8::/127", 3, nil, nil, []string{"2001:db8::", "2001:db8::1"}},
		{"v6 /128", "2001:db8::7/128", 3, nil, nil, []string{"2001:db8::7"}},
		{"zero limit", "10.0.0.0/24", 0, nil, nil, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := usableRange(mustPrefix(t, c.prefix))
			skip := reservedAddrs{}
			for _, a := range addrs(t, c.skip...) {
				skip[a] = slotGateway
			}
			got, err := firstFree(r, c.limit, sliceSource(addrs(t, c.taken...)), skip)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(strs(got)) != fmt.Sprint(c.want) {
				t.Fatalf("firstFree = %v, want %v", strs(got), c.want)
			}
		})
	}
}

func TestFirstFreeEndOfRange(t *testing.T) {
	// Every usable address but the last is taken: the walk must reach it and stop.
	p := mustPrefix(t, "192.168.0.0/24")
	r := usableRange(p)
	var taken []netip.Addr
	for a := r.First; a != r.Last; a = a.Next() {
		taken = append(taken, a)
	}
	got, err := firstFree(r, 10, sliceSource(taken), nil)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(strs(got)) != "[192.168.0.254]" {
		t.Fatalf("got %v", strs(got))
	}
}

func TestFirstFreeHugeRangeIsLazy(t *testing.T) {
	// A /32 IPv6 holds 2^96 addresses: only the requested ones are visited.
	r := usableRange(mustPrefix(t, "2001:db8::/32"))
	calls := 0
	src := func() (netip.Addr, bool, error) {
		calls++
		return netip.Addr{}, false, nil
	}
	got, err := firstFree(r, 256, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 256 || got[0].String() != "2001:db8::1" || got[255].String() != "2001:db8::100" {
		t.Fatalf("unexpected result: %d items, first %s last %s", len(got), got[0], got[len(got)-1])
	}
	if calls != 1 {
		t.Fatalf("source consulted %d times after exhaustion", calls)
	}
}

func TestFirstFreeSourceError(t *testing.T) {
	r := usableRange(mustPrefix(t, "10.0.0.0/24"))
	boom := fmt.Errorf("boom")
	n := 0
	src := func() (netip.Addr, bool, error) {
		n++
		if n == 1 {
			return mustAddr(t, "10.0.0.1"), true, nil
		}
		return netip.Addr{}, false, boom
	}
	if _, err := firstFree(r, 5, src, nil); err != boom {
		t.Fatalf("err = %v, want boom", err)
	}
}
