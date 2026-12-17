package ipmi

import (
	"bytes"
	"testing"
)

func TestChecksum(t *testing.T) {
	cases := []struct {
		in   []byte
		want byte
	}{
		{nil, 0x00},
		{[]byte{0x20, 0x18}, 0xC8},
		{[]byte{0x81, 0x04, 0x01}, 0x7A},
		{[]byte{0xFF, 0x01}, 0x00},
		{[]byte{0x01}, 0xFF},
	}
	for _, c := range cases {
		if got := checksum(c.in); got != c.want {
			t.Errorf("checksum(% X) = 0x%02X, want 0x%02X", c.in, got, c.want)
		}
		if !sumIsZero(append(append([]byte(nil), c.in...), c.want)) {
			t.Errorf("sumIsZero failed for % X", c.in)
		}
	}
}

func TestBuildRequest(t *testing.T) {
	// Get Device ID, rqSeq 1: the classic 20 18 C8 81 04 01 7A frame.
	got := buildRequest(netFnApp, cmdGetDeviceID, 1, nil)
	if want := []byte{0x20, 0x18, 0xC8, 0x81, 0x04, 0x01, 0x7A}; !bytes.Equal(got, want) {
		t.Fatalf("got % X, want % X", got, want)
	}
	// rqSeq is a 6-bit field.
	if got := buildRequest(netFnApp, cmdGetDeviceID, 0x41, nil); got[4] != 0x04 {
		t.Fatalf("rqSeq not masked: % X", got)
	}
	// DCMI Get Power Reading.
	got = buildRequest(netFnDCMI, cmdGetPowerReading, 5, []byte{0xDC, 0x01, 0x00, 0x00})
	want := []byte{0x20, 0xB0, 0x30, 0x81, 0x14, 0x02, 0xDC, 0x01, 0x00, 0x00, 0x8C}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % X, want % X", got, want)
	}
}

func TestParseResponse(t *testing.T) {
	// Response to Get Device ID rqSeq 1: cc 0 + 2 data bytes.
	m := []byte{0x81, 0x1C, 0x63, 0x20, 0x04, 0x01, 0x00, 0x20, 0x81}
	m = append(m, checksum(m[3:]))
	r, err := parseResponse(m)
	if err != nil {
		t.Fatal(err)
	}
	if !r.answers(netFnApp, cmdGetDeviceID, 1) || !bytes.Equal(r.data, []byte{0x00, 0x20, 0x81}) {
		t.Fatalf("parsed %+v", r)
	}
	if r.answers(netFnApp, cmdGetDeviceID, 2) || r.answers(netFnApp, 0x02, 1) || r.answers(netFnDCMI, cmdGetDeviceID, 1) {
		t.Fatal("answers() matched another request")
	}
	m[len(m)-1] = 0 // data is copied, not aliased
	if r.data[2] != 0x81 {
		t.Fatal("response data aliases the input buffer")
	}

	bad := map[string][]byte{
		"short":     {0x81, 0x1C, 0x63, 0x20, 0x04, 0x01, 0x7B},
		"bad chk1":  {0x81, 0x1C, 0x64, 0x20, 0x04, 0x01, 0x00, 0x7B},
		"bad chk2":  {0x81, 0x1C, 0x63, 0x20, 0x04, 0x01, 0x00, 0x7C},
		"empty":     {},
		"truncated": {0x81},
	}
	for name, m := range bad {
		if _, err := parseResponse(m); err == nil {
			t.Errorf("%s: accepted % X", name, m)
		}
	}
}
