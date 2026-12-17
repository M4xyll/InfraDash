package ipmi

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func powerResponse(state byte) []byte {
	return []byte{0x00, 0xDC,
		0xF5, 0x00, // current 245
		0xB4, 0x00, // min 180
		0x9A, 0x01, // max 410
		0x04, 0x01, // avg 260
		0x80, 0xA9, 0x34, 0x69, // timestamp 1765059968
		0x60, 0xEA, 0x00, 0x00, // 60000 ms
		state}
}

func TestParsePowerReading(t *testing.T) {
	r, err := parsePowerReading(powerResponse(0x40))
	if err != nil {
		t.Fatal(err)
	}
	want := PowerReading{Current: 245, Minimum: 180, Maximum: 410, Average: 260,
		Timestamp: time.Unix(0x6934A980, 0).UTC(), Period: time.Minute, Active: true}
	if r != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
	// Trailing bytes (some BMCs append OEM data) are ignored.
	if _, err := parsePowerReading(append(powerResponse(0x40), 0xEE)); err != nil {
		t.Fatal(err)
	}
}

func TestParsePowerReadingErrors(t *testing.T) {
	_, err := parsePowerReading(powerResponse(0x00))
	if !errors.Is(err, ErrNotSupported) || !strings.Contains(err.Error(), "power measurement is not active") {
		t.Errorf("inactive: %v", err)
	}
	for _, cc := range []byte{0xC1, 0xC2, 0xC9, 0xCC, 0xD4, 0xD5, 0xD6} {
		_, err := parsePowerReading([]byte{cc})
		var ce *CompletionError
		if !errors.Is(err, ErrNotSupported) || !errors.As(err, &ce) || ce.Code != cc {
			t.Errorf("cc 0x%02X: %v", cc, err)
		}
	}
	_, err = parsePowerReading([]byte{0xC0}) // node busy: a real failure, not "unsupported"
	var ce *CompletionError
	if errors.Is(err, ErrNotSupported) || !errors.As(err, &ce) || ce.Code != 0xC0 {
		t.Errorf("cc 0xC0: %v", err)
	}
	wrongGroup := powerResponse(0x40)
	wrongGroup[1] = 0x00
	for name, resp := range map[string][]byte{
		"empty": nil, "short": powerResponse(0x40)[:18], "group": wrongGroup,
	} {
		if _, err := parsePowerReading(resp); err == nil || errors.Is(err, ErrNotSupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCompletionError(t *testing.T) {
	e := &CompletionError{NetFn: netFnDCMI, Cmd: cmdGetPowerReading, Code: 0xC1}
	if msg := e.Error(); !strings.Contains(msg, "0xC1") || !strings.Contains(msg, "invalid command") ||
		!strings.Contains(msg, "0x2C") {
		t.Errorf("message %q", msg)
	}
	if !errors.Is(e, ErrNotSupported) || errors.Is(e, ErrAuthentication) {
		t.Error("DCMI 0xC1 classification")
	}
	// The same code on another command is not a DCMI verdict.
	if errors.Is(&CompletionError{NetFn: netFnApp, Cmd: cmdGetDeviceID, Code: 0xC1}, ErrNotSupported) {
		t.Error("Get Device ID 0xC1 classified as ErrNotSupported")
	}
	priv := &CompletionError{NetFn: netFnApp, Cmd: cmdSetSessionPrivilege, Code: 0x81}
	if !errors.Is(priv, ErrAuthentication) || errors.Is(priv, ErrNotSupported) {
		t.Error("Set Session Privilege 0x81 classification")
	}
	for code, want := range map[byte]string{0x05: "OEM", 0x81: "command specific", 0xC0: "node busy", 0xF0: "unknown"} {
		if got := completionCodeText(code); !strings.Contains(got, want) {
			t.Errorf("completionCodeText(0x%02X) = %q", code, got)
		}
	}
}

func TestRAKPStatusError(t *testing.T) {
	if err := rakpStatusError("RAKP 2", 0x0D); !errors.Is(err, ErrAuthentication) || !strings.Contains(err.Error(), "unauthorized name") {
		t.Errorf("0x0D: %v", err)
	}
	if err := rakpStatusError("RAKP 2", 0x01); errors.Is(err, ErrAuthentication) || !strings.Contains(err.Error(), "insufficient resources") {
		t.Errorf("0x01: %v", err)
	}
	if statusText(0x7F) != "unknown status" {
		t.Error("unknown status text")
	}
}
