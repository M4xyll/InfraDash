package collector

import (
	"bufio"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Route flags (linux/route.h).
const (
	rtfUp     = 0x0001
	rtfReject = 0x0200
)

// maxRouteLines bounds the route tables read (full BGP tables can be huge;
// default routes are always near the top of the kernel's FIB dump anyway).
const maxRouteLines = 100_000

// DefaultRouteInterfaces returns the sorted, de-duplicated names of the
// interfaces carrying an IPv4 or IPv6 default route, read from
// <procRoot>/net/route and <procRoot>/net/ipv6_route. A missing table (IPv6
// disabled) is not an error.
func DefaultRouteInterfaces(procRoot string) ([]string, error) {
	set := map[string]bool{}
	for _, t := range []struct {
		file  string
		parse func(io.Reader) ([]string, error)
	}{
		{"net/route", ParseIPv4DefaultRoutes},
		{"net/ipv6_route", ParseIPv6DefaultRoutes},
	} {
		f, err := os.Open(procRoot + "/" + t.file)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		names, err := t.parse(f)
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			set[n] = true
		}
	}
	return sortedKeys(set), nil
}

// ParseIPv4DefaultRoutes parses /proc/net/route and returns the interfaces of
// usable default routes (destination and mask 0.0.0.0, RTF_UP, not
// RTF_REJECT). The first line is the column header.
//
//	Iface  Destination  Gateway   Flags  RefCnt  Use  Metric  Mask      MTU  Window  IRTT
//	eth0   00000000     0101A8C0  0003   0       0    100     00000000  0    0       0
func ParseIPv4DefaultRoutes(r io.Reader) ([]string, error) {
	sc := newLineScanner(r)
	var out []string
	first := true
	for n := 0; sc.Scan() && n < maxRouteLines; n++ {
		fields := strings.Fields(sc.Text())
		if first {
			first = false
			if len(fields) > 0 && fields[0] == "Iface" {
				continue
			}
		}
		if len(fields) < 8 {
			continue
		}
		iface, dest, mask := fields[0], fields[1], fields[7]
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil || !isZeroHex(dest) || !isZeroHex(mask) {
			continue
		}
		if flags&rtfUp == 0 || flags&rtfReject != 0 || iface == "lo" || iface == "*" {
			continue
		}
		out = appendUniqueString(out, iface)
	}
	return out, sc.Err()
}

// ParseIPv6DefaultRoutes parses /proc/net/ipv6_route (no header) and returns
// the interfaces of usable default routes (::/0, RTF_UP, not RTF_REJECT; the
// kernel's "unreachable" default on lo is skipped).
//
//	dest(32 hex) dest_plen src(32 hex) src_plen gateway(32 hex) metric refcnt use flags iface
func ParseIPv6DefaultRoutes(r io.Reader) ([]string, error) {
	sc := newLineScanner(r)
	var out []string
	for n := 0; sc.Scan() && n < maxRouteLines; n++ {
		fields := strings.Fields(sc.Text())
		if len(fields) < 10 {
			continue
		}
		dest, plen, iface := fields[0], fields[1], fields[9]
		flags, err := strconv.ParseUint(fields[8], 16, 32)
		if err != nil || len(dest) != 32 || !isZeroHex(dest) || !isZeroHex(plen) {
			continue
		}
		if flags&rtfUp == 0 || flags&rtfReject != 0 || iface == "lo" {
			continue
		}
		out = appendUniqueString(out, iface)
	}
	return out, sc.Err()
}

// newLineScanner returns a scanner with a bounded line length.
func newLineScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), 64<<10)
	return sc
}

// isZeroHex reports whether s is a non-empty string of '0' characters.
func isZeroHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

func appendUniqueString(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
