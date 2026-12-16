package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// SMART limits. One smartctl call takes a fraction of a second (health,
// attributes and the self-test log in one invocation); a disk with a long
// self-test in progress may block a little longer.
const (
	smartQueryTimeout  = 10 * time.Second // one smartctl call
	smartRefreshEvery  = 5 * time.Minute  // cached snapshot age before re-querying
	smartStartTimeout  = 30 * time.Second // starting a self-test
	smartMaxDisks      = 64
	smartMaxSelfTests  = 8 // self-test log entries requested per disk
)

// smart self-test types the agent knows how to start.
var smartTestTypes = map[string]bool{"short": true, "long": true}

// DetectSmart reports whether smartctl is available on this host.
func DetectSmart() bool {
	_, err := exec.LookPath("smartctl")
	return err == nil
}

// smartCollector reads disk health with smartctl. The snapshot is cached:
// reports every few seconds attach the last snapshot and a refresh runs at
// most every smartRefreshEvery (the data changes slowly).
type smartCollector struct {
	bin   string // smartctl binary
	lsblk string // lsblk binary (tests swap both for fakes)

	mu     sync.Mutex
	disks  []protocol.SmartDisk
	at     time.Time
	stale  bool // a test was started: refresh at the next snapshot call
	now    func() time.Time
}

func newSmartCollector() *smartCollector {
	bin, _ := exec.LookPath("smartctl")
	lsblk, _ := exec.LookPath("lsblk")
	return &smartCollector{bin: bin, lsblk: lsblk, now: time.Now}
}

// snapshot returns the cached disks, refreshing them first when older than
// smartRefreshEvery (or forced after a test start). The refresh is bounded:
// when it exceeds budget, the stale cache is returned and the next call
// retries.
func (s *smartCollector) snapshot(ctx context.Context, st *statusSet) []protocol.SmartDisk {
	s.mu.Lock()
	fresh := s.disks != nil && !s.stale && s.now().Sub(s.at) < smartRefreshEvery
	s.mu.Unlock()
	if fresh {
		return s.cached()
	}

	disks, err := s.collect(ctx)
	s.mu.Lock()
	if err != nil {
		s.stale = false // retry on the next tick, not in a hot loop
		if s.disks == nil {
			s.disks = []protocol.SmartDisk{}
		}
		s.mu.Unlock()
		st.add(NameSmart, StateFailed, err.Error())
		return s.cached()
	}
	s.disks, s.at, s.stale = disks, s.now(), false
	s.mu.Unlock()
	st.add(NameSmart, StateOK, fmt.Sprintf("%d disk(s)", len(disks)))
	return disks
}

// cached returns a copy of the current snapshot.
func (s *smartCollector) cached() []protocol.SmartDisk {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]protocol.SmartDisk(nil), s.disks...)
}

// collect enumerates the physical disks and queries each one.
func (s *smartCollector) collect(ctx context.Context) ([]protocol.SmartDisk, error) {
	devices, err := s.listDisks(ctx)
	if err != nil {
		return nil, err
	}
	if len(devices) == 0 {
		return []protocol.SmartDisk{}, nil
	}
	disks := make([]protocol.SmartDisk, 0, len(devices))
	var failures []string
	for _, dev := range devices {
		d, err := s.query(ctx, dev)
		if err != nil {
			failures = append(failures, dev+": "+err.Error())
			continue
		}
		disks = append(disks, d)
	}
	if len(disks) == 0 && len(failures) > 0 {
		return nil, errors.New(strings.Join(failures, "; "))
	}
	return disks, nil
}

// listDisks enumerates the physical disks with lsblk (TYPE=disk; partitions,
// roms, loops and zram devices are not SMART-able through smartctl device
// nodes). Removable disks are included: USB disks often support SMART too.
func (s *smartCollector) listDisks(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, smartQueryTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.lsblk, "-dn", "-o", "PATH,TYPE", "--json").Output()
	if err != nil {
		return nil, fmt.Errorf("lsblk: %w", err)
	}
	var parsed struct {
		Blockdevices []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil, fmt.Errorf("lsblk output: %w", err)
	}
	devices := make([]string, 0, len(parsed.Blockdevices))
	for _, d := range parsed.Blockdevices {
		if d.Type == "disk" && d.Path != "" {
			devices = append(devices, d.Path)
		}
	}
	if len(devices) > smartMaxDisks {
		devices = devices[:smartMaxDisks]
	}
	return devices, nil
}

// smartctlJSON is the subset of smartctl --json this collector reads
// (ATA and NVMe drives alike: smartctl maps both onto smart_status,
// temperature and power_on_time).
type smartctlJSON struct {
	SmartStatus *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	ModelName      string `json:"model_name"`
	ModelFamily    string `json:"model_family"`
	SerialNumber   string `json:"serial_number"`
	Device         *struct {
		Name string `json:"name"`
	} `json:"device"`
	Temperature *struct {
		Current int `json:"current"`
	} `json:"temperature"`
	PowerOnTime *struct {
		Hours int64 `json:"hours"`
	} `json:"power_on_time"`
	SelfTestLog *struct {
		Entries []struct {
			Type        *struct {
				Name string `json:"name"`
			} `json:"type"`
			Status struct {
				Value int    `json:"value"`
				Text  string `json:"string"`
			} `json:"status"`
			PowerOnHours int64 `json:"power_on_hours"`
		} `json:"table"`
	} `json:"self_test_log"`
}

// query reads the health of one disk: smartctl --json -H -A -l selftest.
func (s *smartCollector) query(ctx context.Context, device string) (protocol.SmartDisk, error) {
	ctx, cancel := context.WithTimeout(ctx, smartQueryTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.bin, "--json", "-H", "-A", "-l", "selftest", device).Output()
	if err != nil {
		// smartctl exits non-zero when its "bits are set" (failing health,
		// unavailable attributes…): the JSON is still printed and parsed
		// below. Only a call with no output at all is a real failure.
		if len(out) == 0 {
			return protocol.SmartDisk{}, fmt.Errorf("smartctl %s: %w", device, err)
		}
	}
	var j smartctlJSON
	if err := json.Unmarshal(out, &j); err != nil {
		return protocol.SmartDisk{}, fmt.Errorf("smartctl %s output: %w", device, err)
	}
	d := protocol.SmartDisk{
		Device: device,
		Model:  strings.TrimSpace(j.ModelFamily + " " + j.ModelName),
		Serial: strings.TrimSpace(j.SerialNumber),
		Health: "unknown",
	}
	if d.Model == "" {
		d.Model = strings.TrimSpace(j.ModelName)
	}
	if j.SmartStatus != nil {
		d.Health = "passed"
		if !j.SmartStatus.Passed {
			d.Health = "failed"
		}
	}
	if j.Temperature != nil && j.Temperature.Current != 0 {
		t := j.Temperature.Current
		d.TemperatureC = &t
	}
	if j.PowerOnTime != nil && j.PowerOnTime.Hours > 0 {
		h := j.PowerOnTime.Hours
		d.PowerOnHours = &h
	}
	if j.SelfTestLog != nil && len(j.SelfTestLog.Entries) > 0 {
		e := j.SelfTestLog.Entries[0] // newest first in smartctl output
		if e.Type != nil && e.Status.Text != "" {
			hours := e.PowerOnHours
			d.LastSelfTest = &protocol.SmartSelfTest{
				Type:         smartTestTypeName(e.Type.Name),
				Status:       strings.TrimSpace(e.Status.Text),
				PowerOnHours: &hours,
			}
		}
	}
	return d, nil
}

// smartTestTypeName maps a smartctl self-test log type to short|long (the
// types the UI offers); other types (offline, conveyance…) are lower-cased
// as-is.
func smartTestTypeName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "short offline", "short":
		return "short"
	case "extended", "long", "extended offline":
		return "long"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

// StartTest begins a SMART self-test on a device: smartctl -t short|long.
// The drive runs the test on its own; the agent only waits for smartctl to
// acknowledge the start. The result is read from the self-test log by later
// refreshes.
func (s *smartCollector) StartTest(ctx context.Context, device, typ string) error {
	if !smartTestTypes[typ] {
		return fmt.Errorf("unknown SMART test type %q", typ)
	}
	ctx, cancel := context.WithTimeout(ctx, smartStartTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.bin, "-t", typ, device).CombinedOutput()
	if err != nil {
		return fmt.Errorf("smartctl -t %s %s: %w: %s", typ, device, err, firstLines(string(out), 3))
	}
	// The next snapshot must re-read the disks so the running test (and
	// later its result) shows up.
	s.mu.Lock()
	s.stale = true
	s.mu.Unlock()
	return nil
}

// StartTests runs the tests requested by the server, one goroutine per
// device, and reports per-test failures through the returned map (test id →
// error). It never blocks the report loop for long: starting a test is
// bounded by smartStartTimeout.
func (s *smartCollector) StartTests(ctx context.Context, tests []protocol.SmartTestRequest, log *slog.Logger) map[string]error {
	if s == nil || len(tests) == 0 {
		return nil
	}
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		failed = map[string]error{}
	)
	for _, t := range tests {
		if !smartTestTypes[t.Type] {
			mu.Lock()
			failed[t.ID] = fmt.Errorf("unknown SMART test type %q", t.Type)
			mu.Unlock()
			continue
		}
		wg.Go(func() {
			err := s.StartTest(ctx, t.Device, t.Type)
			if err != nil {
				log.Warn("SMART self-test not started", "device", t.Device, "type", t.Type, "err", err)
				mu.Lock()
				failed[t.ID] = err
				mu.Unlock()
				return
			}
			log.Info("SMART self-test started", "device", t.Device, "type", t.Type)
		})
	}
	wg.Wait()
	return failed
}

// firstLines returns the first n non-empty lines of s.
func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, " | ")
}
