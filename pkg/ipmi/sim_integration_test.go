package ipmi

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Integration tests against an independent BMC implementation, e.g. OpenIPMI's
// ipmi_sim. Skipped unless configured:
//
//	INFRADASH_IPMI_SIM_ADDR      host:port of the simulator (required)
//	INFRADASH_IPMI_SIM_USER      user name (USER privilege is enough)
//	INFRADASH_IPMI_SIM_PASSWORD  its password
//	INFRADASH_IPMI_SIM_SUITES    cipher suites the simulator supports (default "3,17")
//
// ipmi_sim (OpenIPMI 2.0.37) implements RAKP-HMAC-SHA1 but not SHA-256, so
// run it with INFRADASH_IPMI_SIM_SUITES=3: auto mode then exercises the
// 17 → 3 fallback against a real "invalid authentication algorithm" reply.

func simConfig(t *testing.T) Config {
	t.Helper()
	addr := os.Getenv("INFRADASH_IPMI_SIM_ADDR")
	if addr == "" {
		t.Skip("INFRADASH_IPMI_SIM_ADDR not set")
	}
	return Config{
		Address:  addr,
		Username: os.Getenv("INFRADASH_IPMI_SIM_USER"),
		Password: os.Getenv("INFRADASH_IPMI_SIM_PASSWORD"),
		Timeout:  time.Second,
	}
}

func simSuites(t *testing.T) []int {
	t.Helper()
	raw := os.Getenv("INFRADASH_IPMI_SIM_SUITES")
	if raw == "" {
		raw = "3,17"
	}
	var out []int
	for _, f := range strings.Split(raw, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			t.Fatalf("INFRADASH_IPMI_SIM_SUITES: %v", err)
		}
		out = append(out, n)
	}
	return out
}

func TestSimSessionAndDeviceID(t *testing.T) {
	base := simConfig(t)
	for _, suite := range simSuites(t) {
		t.Run("suite"+strconv.Itoa(suite), func(t *testing.T) {
			cfg := base
			cfg.CipherSuite = suite
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			s, err := Dial(ctx, cfg)
			if err != nil {
				t.Fatalf("Dial: %v", err)
			}
			if s.CipherSuite() != suite {
				t.Errorf("CipherSuite() = %d, want %d", s.CipherSuite(), suite)
			}
			for i := range 3 { // several commands: sequence numbers must keep being accepted
				resp, err := s.Command(ctx, netFnApp, cmdGetDeviceID, nil)
				if err != nil {
					t.Fatalf("Get Device ID #%d: %v", i, err)
				}
				if resp[0] != 0 || len(resp) < 12 {
					t.Fatalf("Get Device ID #%d: % X", i, resp)
				}
				if i == 0 {
					t.Logf("Get Device ID: device 0x%02X rev 0x%02X fw %d.%02x IPMI %d.%d",
						resp[1], resp[2], resp[3]&0x7F, resp[4], resp[5]&0x0F, resp[5]>>4)
				}
			}
			if err := s.Close(ctx); err != nil {
				t.Errorf("Close: %v", err)
			}
			if err := s.Close(ctx); err != nil {
				t.Errorf("second Close: %v", err)
			}
		})
	}
}

func TestSimAutoSuite(t *testing.T) {
	cfg := simConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, err := Dial(ctx, cfg)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer s.Close(ctx)
	want := 17
	if !containsInt(simSuites(t), 17) {
		want = 3
	}
	if s.CipherSuite() != want {
		t.Errorf("auto negotiated suite %d, want %d", s.CipherSuite(), want)
	}
}

func TestSimWrongPassword(t *testing.T) {
	cfg := simConfig(t)
	cfg.Password = "definitely-wrong"
	cfg.CipherSuite = simSuites(t)[0]
	_, err := Dial(context.Background(), cfg)
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("err = %v, want ErrAuthentication", err)
	}
	if strings.Contains(err.Error(), cfg.Password) {
		t.Fatal("error leaks the password")
	}
}

func TestSimPowerReading(t *testing.T) {
	cfg := simConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := GetPowerReading(ctx, cfg)
	if err == nil {
		t.Logf("power reading: %+v", r)
		return
	}
	var ce *CompletionError
	if !errors.Is(err, ErrNotSupported) && !errors.As(err, &ce) {
		t.Fatalf("GetPowerReading: %v (want a reading, ErrNotSupported or a CompletionError)", err)
	}
	t.Logf("GetPowerReading: %v", err)
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
