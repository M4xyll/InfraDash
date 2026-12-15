package proxmox

import "testing"

func TestParseSize(t *testing.T) {
	tests := map[string]uint64{
		"0":                    0,
		"4096":                 4096,
		"100K":                 100 << 10,
		"512M":                 512 << 20,
		"32G":                  32 << 30,
		"1T":                   1 << 40,
		"2P":                   2 << 50,
		"32g":                  32 << 30,
		"1.5G":                 1536 << 20,
		"0.5K":                 512,
		"1.0001K":              1024, // fractional bytes rounded down
		"8GB":                  8 << 30,
		"8GiB":                 8 << 30,
		"8gib":                 8 << 30,
		"123B":                 123,
		" 16G ":                16 << 30,
		"3907018584K":          3907018584 << 10,
		"16383P":               16383 << 50,
		"0000000032G":          32 << 30,
		"18446744073709551615": 18446744073709551615,
	}
	for in, want := range tests {
		got, err := ParseSize(in)
		if err != nil {
			t.Errorf("ParseSize(%q) error: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParseSize(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseSizeErrors(t *testing.T) {
	for _, in := range []string{
		"", "G", "-1G", "1.G", ".5G", "1,5G", "1X", "1KK", "1 2G", "1e3", "1/2G", "IB", "10IB",
		"16384P", "18446744073709551616", "0x10", "1" + string(make([]byte, 80)),
	} {
		if v, err := ParseSize(in); err == nil {
			t.Errorf("ParseSize(%q) = %d, want error", in, v)
		}
	}
}

func TestParseSizeOrZero(t *testing.T) {
	if parseSizeOrZero("") != 0 || parseSizeOrZero("bogus") != 0 || parseSizeOrZero("1K") != 1024 {
		t.Error("parseSizeOrZero misbehaves")
	}
}
