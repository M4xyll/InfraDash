package format

import (
	"testing"
	"time"
)

func TestBytes(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1000: "1.0 kB", 11_853_824: "11.9 MB", 3_200_000_000: "3.2 GB"} {
		if got := Bytes(n); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", n, got, want)
		}
	}
	if Rate(0) != "–" || Rate(7_000_000) != "7.0 MB/s" {
		t.Error("Rate wrong")
	}
}

func TestDuration(t *testing.T) {
	cases := map[time.Duration]string{
		0: "0s", 850 * time.Millisecond: "850ms", 2400 * time.Millisecond: "2.4s",
		42 * time.Second: "42s", 65 * time.Second: "1m05s",
	}
	for d, want := range cases {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
	if ETA(0) != "" || ETA(300*time.Millisecond) != "<1s" || ETA(3*time.Second) != "3.0s" {
		t.Errorf("ETA wrong: %q %q %q", ETA(0), ETA(300*time.Millisecond), ETA(3*time.Second))
	}
}

func TestMiscFormat(t *testing.T) {
	if Percent(0.456) != "46%" || Percent(2) != "100%" || Percent(-1) != "0%" {
		t.Error("Percent wrong")
	}
	if Version("1.2.3") != "v1.2.3" || Version("v1.2.3") != "v1.2.3" || Version("") != "unknown" || Version("dev") != "dev" {
		t.Error("Version wrong")
	}
	if m := Mask("ide_abcdefghijklmnopqrstuvwxyz"); m != "ide_••••••••wxyz" {
		t.Errorf("Mask = %q", m)
	}
}
