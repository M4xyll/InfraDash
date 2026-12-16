package collector

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeSmartctl writes a shell script that prints fixture (or exits non-zero
// after printing, like smartctl does when its bits are set) and returns a
// smartCollector running it.
func fakeSmartctl(t *testing.T, script string) *smartCollector {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "smartctl")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	s := newSmartCollector()
	s.bin = bin
	return s
}

// fakeLSBlk swaps the device enumeration for a script printing the given
// lsblk --json output.
func fakeLSBlk(s *smartCollector, t *testing.T, lsblkJSON string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "lsblk")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ncat <<'EOF'\n"+lsblkJSON+"\nEOF"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.lsblk = bin
}

func TestSmartQueryATA(t *testing.T) {
	const ataJSON = `{
	  "model_family": "Western Digital Red",
	  "model_name": "WDC WD40EFRX-68N32N",
	  "serial_number": "WD-WCC4E1234567",
	  "smart_status": {"passed": true},
	  "temperature": {"current": 38},
	  "power_on_time": {"hours": 4200},
	  "self_test_log": {"table": [
	    {"type": {"name": "Short offline"}, "status": {"value": 0, "string": "Completed without error"}, "power_on_hours": 4199},
	    {"type": {"name": "Extended offline"}, "status": {"value": 0, "string": "Completed without error"}, "power_on_hours": 3000}
	  ]}
	}`
	s := fakeSmartctl(t, `echo '`+ataJSON+`'`)
	d, err := s.query(context.Background(), "/dev/sda")
	if err != nil {
		t.Fatal(err)
	}
	if d.Device != "/dev/sda" || d.Model != "Western Digital Red WDC WD40EFRX-68N32N" ||
		d.Serial != "WD-WCC4E1234567" || d.Health != "passed" ||
		d.TemperatureC == nil || *d.TemperatureC != 38 ||
		d.PowerOnHours == nil || *d.PowerOnHours != 4200 {
		t.Fatalf("disk %+v", d)
	}
	if d.LastSelfTest == nil || d.LastSelfTest.Type != "short" ||
		d.LastSelfTest.Status != "Completed without error" || *d.LastSelfTest.PowerOnHours != 4199 {
		t.Fatalf("last self-test %+v", d.LastSelfTest)
	}
}

func TestSmartQueryNVMeFailingHealth(t *testing.T) {
	// smartctl exits non-zero (health failed) but still prints JSON.
	const nvmeJSON = `{
	  "model_name": "Samsung SSD 990 PRO 1TB",
	  "serial_number": "S6Z1NJ0R123456",
	  "smart_status": {"passed": false},
	  "temperature": {"current": 52},
	  "power_on_time": {"hours": 100}
	}`
	s := fakeSmartctl(t, `echo '`+nvmeJSON+`'; exit 4`)
	d, err := s.query(context.Background(), "/dev/nvme0n1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Health != "failed" || d.Model != "Samsung SSD 990 PRO 1TB" || *d.TemperatureC != 52 {
		t.Fatalf("disk %+v", d)
	}
	if d.LastSelfTest != nil {
		t.Fatalf("no self-test log expected, got %+v", d.LastSelfTest)
	}
}

func TestSmartQueryNoOutput(t *testing.T) {
	// A call with no output at all is a real failure, exit code aside.
	s := fakeSmartctl(t, `exit 4`)
	if _, err := s.query(context.Background(), "/dev/sda"); err == nil {
		t.Fatal("expected an error for empty output")
	}
}

func TestSmartTestTypeName(t *testing.T) {
	cases := map[string]string{
		"Short offline":    "short",
		"short":            "short",
		"Extended":         "long",
		"extended offline": "long",
		"Offline":          "offline",
		"Conveyance":       "conveyance",
	}
	for in, want := range cases {
		if got := smartTestTypeName(in); got != want {
			t.Fatalf("smartTestTypeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSmartSnapshotCaching(t *testing.T) {
	s := fakeSmartctl(t, `echo '{"model_name": "X", "smart_status": {"passed": true}}'`)
	fakeLSBlk(s, t, smartLSBlkOneDisk(t))
	st := &statusSet{}
	now := time.Now()
	s.now = func() time.Time { return now }

	d1 := s.snapshot(context.Background(), st)
	d2 := s.snapshot(context.Background(), st) // cached: no second collection
	if len(d1) != 1 || len(d2) != 1 || d1[0].Device != d2[0].Device {
		t.Fatalf("snapshots %v then %v", d1, d2)
	}

	// After the refresh window the snapshot is re-collected.
	now = now.Add(smartRefreshEvery + time.Minute)
	d3 := s.snapshot(context.Background(), st)
	if len(d3) != 1 {
		t.Fatalf("refreshed snapshot %v", d3)
	}
}

// smartLSBlkOneDisk returns the lsblk --json output of a machine with one
// disk (partitions and a loop device are filtered out by listDisks).
func smartLSBlkOneDisk(t *testing.T) string {
	t.Helper()
	return `{"blockdevices": [
	  {"path": "/dev/sda", "type": "disk"},
	  {"path": "/dev/sda1", "type": "part"},
	  {"path": "/dev/loop0", "type": "loop"}
	]}`
}

func TestSmartStartTestValidation(t *testing.T) {
	s := fakeSmartctl(t, `echo 'Test will complete'; exit 0`)
	if err := s.StartTest(context.Background(), "/dev/sda", "medium"); err == nil {
		t.Fatal("unknown type accepted")
	}
	if err := s.StartTest(context.Background(), "/dev/sda", "short"); err != nil {
		t.Fatalf("short test: %v", err)
	}
	// Starting a test marks the snapshot stale so the next cycle refreshes.
	s.mu.Lock()
	stale := s.stale
	s.mu.Unlock()
	if !stale {
		t.Fatal("snapshot not marked stale after a test start")
	}
}
