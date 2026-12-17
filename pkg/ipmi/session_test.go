package ipmi

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// Client ↔ fake BMC tests (see fakebmc_test.go).

func fakeConfig(b *fakeBMC, suite int) Config {
	return Config{Address: b.addr(), Username: b.opts.user, Password: b.opts.password,
		CipherSuite: suite, Timeout: 300 * time.Millisecond}
}

func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestPowerReadingBothSuites(t *testing.T) {
	for _, suite := range []int{3, 17} {
		t.Run(map[int]string{3: "suite3", 17: "suite17"}[suite], func(t *testing.T) {
			b := startFakeBMC(t, defaultFakeOptions())
			r, err := GetPowerReading(testCtx(t), fakeConfig(b, suite))
			if err != nil {
				t.Fatalf("GetPowerReading: %v", err)
			}
			want := PowerReading{Current: fakePowerCurrent, Minimum: fakePowerMin, Maximum: fakePowerMax,
				Average: fakePowerAvg, Timestamp: time.Unix(fakePowerTime, 0).UTC(),
				Period: fakePowerPeriod * time.Millisecond, Active: true}
			if r != want {
				t.Fatalf("reading = %+v, want %+v", r, want)
			}
			_, reqs, _, closes := b.snapshot()
			if closes != 1 {
				t.Errorf("Close Session sent %d times, want 1", closes)
			}
			// Set Session Privilege, Get Power Reading, Close Session; sequence numbers from 1.
			if len(reqs) != 3 || reqs[0].cmd != cmdSetSessionPrivilege || reqs[0].data[0] != privUser {
				t.Fatalf("requests = %+v", reqs)
			}
			for i, r := range reqs {
				if r.seq != uint32(i+1) {
					t.Errorf("request %d has session sequence %d, want %d", i, r.seq, i+1)
				}
			}
		})
	}
}

func TestDialCommandClose(t *testing.T) {
	b := startFakeBMC(t, defaultFakeOptions())
	ctx := testCtx(t)
	s, err := Dial(ctx, fakeConfig(b, 17))
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	if s.CipherSuite() != 17 {
		t.Errorf("CipherSuite() = %d", s.CipherSuite())
	}
	for range 70 { // more than 64 requests: rqSeq wraps
		resp, err := s.Command(ctx, netFnApp, cmdGetDeviceID, nil)
		if err != nil || len(resp) != 12 || resp[0] != 0 || resp[1] != 0x20 {
			t.Fatalf("Get Device ID: % X, %v", resp, err)
		}
	}
	resp, err := s.Command(ctx, 0x30, 0x55, []byte{1, 2, 3}) // unknown command: cc is data, not an error
	if err != nil || len(resp) != 1 || resp[0] != 0xC1 {
		t.Fatalf("unknown command: % X, %v", resp, err)
	}
	if err := s.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := s.Close(ctx); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := s.Command(ctx, netFnApp, cmdGetDeviceID, nil); err == nil {
		t.Fatal("Command after Close succeeded")
	}
	if _, _, _, closes := b.snapshot(); closes != 1 {
		t.Errorf("Close Session sent %d times, want 1", closes)
	}
}

func TestConcurrentCommands(t *testing.T) {
	b := startFakeBMC(t, defaultFakeOptions())
	ctx := testCtx(t)
	s, err := Dial(ctx, fakeConfig(b, 3))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(ctx)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			for range 5 {
				if resp, err := s.Command(ctx, netFnApp, cmdGetDeviceID, nil); err != nil || resp[0] != 0 {
					errs <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Command: %v", err)
	}
}

func TestAutoSuite(t *testing.T) {
	cases := []struct {
		name      string
		supported []int
		want      int
	}{
		{"prefers 17", []int{3, 17}, 17},
		{"falls back to 3", []int{3}, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := defaultFakeOptions()
			opts.suites = tc.supported
			b := startFakeBMC(t, opts)
			ctx := testCtx(t)
			s, err := Dial(ctx, fakeConfig(b, 0))
			if err != nil {
				t.Fatalf("Dial: %v", err)
			}
			defer s.Close(ctx)
			if s.CipherSuite() != tc.want {
				t.Fatalf("CipherSuite() = %d, want %d", s.CipherSuite(), tc.want)
			}
			if _, err := s.Command(ctx, netFnDCMI, cmdGetPowerReading, []byte{0xDC, 1, 0, 0}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestExplicitSuiteRejected(t *testing.T) {
	opts := defaultFakeOptions()
	opts.suites = []int{3}
	b := startFakeBMC(t, opts)
	_, err := Dial(testCtx(t), fakeConfig(b, 17))
	if err == nil || errors.Is(err, ErrTimeout) || !strings.Contains(err.Error(), "0x11") {
		t.Fatalf("err = %v, want an open session rejection (status 0x11)", err)
	}
}

func TestAuthenticationFailures(t *testing.T) {
	for _, suite := range []int{3, 17} {
		b := startFakeBMC(t, defaultFakeOptions())
		cfg := fakeConfig(b, suite)
		cfg.Password = "wrong-password"
		_, err := Dial(testCtx(t), cfg)
		if !errors.Is(err, ErrAuthentication) {
			t.Fatalf("suite %d wrong password: err = %v, want ErrAuthentication", suite, err)
		}
		if strings.Contains(err.Error(), cfg.Password) || strings.Contains(err.Error(), b.opts.password) {
			t.Fatal("error leaks a password")
		}

		cfg = fakeConfig(b, suite)
		cfg.Username = "nobody"
		if _, err := Dial(testCtx(t), cfg); !errors.Is(err, ErrAuthentication) || !strings.Contains(err.Error(), "unauthorized name") {
			t.Fatalf("suite %d unknown user: err = %v, want ErrAuthentication (unauthorized name)", suite, err)
		}
	}
}

func TestPrivilegeRefused(t *testing.T) {
	opts := defaultFakeOptions()
	opts.maxPriv = 0x01 // callback-only user
	b := startFakeBMC(t, opts)
	_, err := Dial(testCtx(t), fakeConfig(b, 3))
	var ce *CompletionError
	if !errors.Is(err, ErrAuthentication) || !errors.As(err, &ce) || ce.Code != 0x81 {
		t.Fatalf("err = %v, want ErrAuthentication with completion code 0x81", err)
	}
	if _, _, _, closes := b.snapshot(); closes != 1 {
		t.Errorf("session not closed after the failed Dial (closes = %d)", closes)
	}
}

// A higher privilege is requested in Open Session, RAKP 1 (and so in every
// RAKP HMAC, which the fake BMC verifies) and Set Session Privilege.
func TestPrivilegeAdministrator(t *testing.T) {
	for _, suite := range []int{3, 17} {
		opts := defaultFakeOptions()
		opts.maxPriv = PrivilegeAdministrator
		b := startFakeBMC(t, opts)
		cfg := fakeConfig(b, suite)
		cfg.Privilege = PrivilegeAdministrator
		if _, err := GetPowerReading(testCtx(t), cfg); err != nil {
			t.Fatalf("suite %d: GetPowerReading: %v", suite, err)
		}
		_, reqs, _, _ := b.snapshot()
		if len(reqs) == 0 || reqs[0].cmd != cmdSetSessionPrivilege || reqs[0].data[0] != PrivilegeAdministrator {
			t.Fatalf("suite %d: requests = %+v", suite, reqs)
		}

		// A user limited to USER cannot raise its session.
		b = startFakeBMC(t, defaultFakeOptions())
		cfg = fakeConfig(b, suite)
		cfg.Privilege = PrivilegeOperator
		if _, err := Dial(testCtx(t), cfg); !errors.Is(err, ErrAuthentication) {
			t.Fatalf("suite %d: operator session for a USER account: err = %v, want ErrAuthentication", suite, err)
		}
	}
}

func TestPowerReadingNotSupported(t *testing.T) {
	opts := defaultFakeOptions()
	opts.dcmiCC = 0xC1
	b := startFakeBMC(t, opts)
	_, err := GetPowerReading(testCtx(t), fakeConfig(b, 3))
	var ce *CompletionError
	if !errors.Is(err, ErrNotSupported) || !errors.As(err, &ce) || ce.Code != 0xC1 || ce.NetFn != netFnDCMI {
		t.Fatalf("err = %v, want ErrNotSupported with completion code 0xC1", err)
	}
	if _, _, _, closes := b.snapshot(); closes != 1 {
		t.Errorf("session not closed (closes = %d)", closes)
	}
}

func TestPowerMeasurementInactive(t *testing.T) {
	opts := defaultFakeOptions()
	opts.dcmiState = 0x00
	b := startFakeBMC(t, opts)
	_, err := GetPowerReading(testCtx(t), fakeConfig(b, 17))
	if !errors.Is(err, ErrNotSupported) || !strings.Contains(err.Error(), "not active") {
		t.Fatalf("err = %v, want ErrNotSupported (not active)", err)
	}
}

func TestTimeout(t *testing.T) {
	opts := defaultFakeOptions()
	opts.silent = true
	b := startFakeBMC(t, opts)
	cfg := fakeConfig(b, 0)
	cfg.Timeout, cfg.Retries = 50*time.Millisecond, 1
	start := time.Now()
	_, err := GetPowerReading(testCtx(t), cfg)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %s", d)
	}
	if packets, _, _, _ := b.snapshot(); packets != 2 {
		t.Errorf("BMC received %d datagrams, want 2 (1 + 1 retry)", packets)
	}

	cfg.Retries = -1
	_, err = Dial(testCtx(t), cfg)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if packets, _, _, _ := b.snapshot(); packets != 3 {
		t.Errorf("BMC received %d datagrams in total, want 3 (no retry)", packets)
	}
}

func TestContextCancel(t *testing.T) {
	opts := defaultFakeOptions()
	opts.silent = true
	b := startFakeBMC(t, opts)
	cfg := fakeConfig(b, 3)
	cfg.Timeout = 30 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := Dial(ctx, cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("cancellation took %s", d)
	}

	dctx, dcancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer dcancel()
	if _, err := Dial(dctx, cfg); !errors.Is(err, ErrTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want ErrTimeout and DeadlineExceeded", err)
	}
}

func TestTamperedAuthCodeRejected(t *testing.T) {
	opts := defaultFakeOptions()
	opts.tamperCmd = cmdGetDeviceID
	b := startFakeBMC(t, opts)
	ctx := testCtx(t)
	cfg := fakeConfig(b, 17)
	cfg.Timeout, cfg.Retries = 100*time.Millisecond, 1
	s, err := Dial(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(ctx)
	_, err = s.Command(ctx, netFnApp, cmdGetDeviceID, nil)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want the tampered replies to be ignored (ErrTimeout)", err)
	}
	if _, _, replies, _ := b.snapshot(); replies < 3 { // Set Session Privilege + 2 tampered
		t.Fatalf("BMC sent %d replies; the test did not exercise tampering", replies)
	}
	// The session survives forged datagrams.
	if resp, err := s.Command(ctx, netFnDCMI, cmdGetPowerReading, []byte{0xDC, 1, 0, 0}); err != nil || resp[0] != 0 {
		t.Fatalf("after tampering: % X, %v", resp, err)
	}
}

func TestRetransmissionUsesNewSequence(t *testing.T) {
	opts := defaultFakeOptions()
	opts.dropCmd, opts.dropCount = cmdGetPowerReading, 1
	b := startFakeBMC(t, opts)
	cfg := fakeConfig(b, 3)
	cfg.Timeout = 100 * time.Millisecond
	if _, err := GetPowerReading(testCtx(t), cfg); err != nil {
		t.Fatalf("GetPowerReading: %v", err)
	}
	_, reqs, _, _ := b.snapshot()
	var power []fakeRequest
	for _, r := range reqs {
		if r.cmd == cmdGetPowerReading && r.netFn == netFnDCMI {
			power = append(power, r)
		}
	}
	if len(power) != 2 || power[0].rqSeq != power[1].rqSeq || power[1].seq <= power[0].seq {
		t.Fatalf("retransmission: %+v (want same rqSeq, increasing session sequence)", power)
	}
}

func TestStrayDatagramsIgnored(t *testing.T) {
	opts := defaultFakeOptions()
	opts.noise = true
	b := startFakeBMC(t, opts)
	if _, err := GetPowerReading(testCtx(t), fakeConfig(b, 17)); err != nil {
		t.Fatalf("GetPowerReading with stray datagrams: %v", err)
	}
}

func TestDialRejectsInvalidConfig(t *testing.T) {
	_, err := Dial(context.Background(), Config{Address: "nope"})
	if err == nil {
		t.Fatal("Dial accepted an invalid address")
	}
}

func TestDialHook(t *testing.T) {
	b := startFakeBMC(t, defaultFakeOptions())
	cfg := fakeConfig(b, 3)
	var network, address string
	cfg.Dial = func(ctx context.Context, n, a string) (net.Conn, error) {
		network, address = n, a
		return (&net.Dialer{}).DialContext(ctx, n, a)
	}
	s, err := Dial(testCtx(t), cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Close(testCtx(t))
	if network != "udp" || address != b.addr() {
		t.Fatalf("hook called with %q %q", network, address)
	}

	denied := errors.New("destination not allowed")
	cfg.Dial = func(context.Context, string, string) (net.Conn, error) { return nil, denied }
	if _, err := Dial(testCtx(t), cfg); !errors.Is(err, denied) {
		t.Fatalf("err = %v, want the policy error", err)
	}
}

func TestPortUnreachable(t *testing.T) {
	l, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	addr := l.LocalAddr().String()
	l.Close() // nothing listens there any more: the kernel answers ICMP port unreachable
	cfg := Config{Address: addr, Username: "u", Password: "p", Timeout: 50 * time.Millisecond, Retries: 1}
	_, err = Dial(testCtx(t), cfg)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	t.Logf("closed port: %v", err)
}
