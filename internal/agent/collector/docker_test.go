package collector

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

const webID = "8dfafdbc3a40aa5cbb8d5ad1c0b5d8b8b2e1c3b8d4f5a6e7f8091a2b3c4d5e6f"

func loadStats(t *testing.T, name string) *dockerStats {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var s dockerStats
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func TestContainerReportAcrossTicks(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	ref := protocol.DockerContainerRef(webID)

	first, sample := containerReport(ref, "running", loadStats(t, "docker_stats_v2_t1.json"), nil, now)
	if first.CPUPercent != 0 || first.NetRxBps != 0 || first.DiskReadBps != 0 {
		t.Fatalf("first tick must have no rates: %+v", first)
	}
	if first.MemoryUsed != 524288000-104857600 || first.MemoryTotal != 2147483648 {
		t.Fatalf("memory = %d/%d", first.MemoryUsed, first.MemoryTotal)
	}

	second, _ := containerReport(ref, "running", loadStats(t, "docker_stats_v2_t2.json"), &sample, now.Add(10*time.Second))
	// cpu_delta 20e9 / system_delta 4e10 × 4 CPUs × 100 = 200 %.
	if second.CPUPercent != 200 {
		t.Errorf("cpu = %v, want 200", second.CPUPercent)
	}
	// 12.5 MB received in 10 s = 10 Mb/s; 1.25 MB read in 10 s = 1 Mb/s.
	if second.NetRxBps != 10_000_000 || second.NetTxBps != 0 {
		t.Errorf("net = %d/%d", second.NetRxBps, second.NetTxBps)
	}
	if second.DiskReadBps != 1_000_000 || second.DiskWriteBps != 0 {
		t.Errorf("disk = %d/%d", second.DiskReadBps, second.DiskWriteBps)
	}
	if second.ExternalRef != ref || second.State != "running" {
		t.Errorf("identity = %+v", second)
	}

	// Counters going backwards (container restarted): no spike.
	reset, _ := containerReport(ref, "running", loadStats(t, "docker_stats_v2_t1.json"), &sample, now.Add(20*time.Second))
	if reset.NetRxBps != 0 || reset.CPUPercent != 0 {
		t.Errorf("reset produced rates: %+v", reset)
	}
}

func TestContainerReportCgroupV1WithPreCPU(t *testing.T) {
	rep, _ := containerReport("docker:x", "running", loadStats(t, "docker_stats_v1_precpu.json"), nil, time.Now())
	// precpu present: 1e9/2e9 × 2 (len(percpu_usage)) × 100 = 100 %.
	if rep.CPUPercent != 100 {
		t.Errorf("cpu = %v", rep.CPUPercent)
	}
	// total_inactive_file larger than usage: usage is kept; "unlimited" limit → 0.
	if rep.MemoryUsed != 104857600 || rep.MemoryTotal != 0 {
		t.Errorf("memory = %d/%d", rep.MemoryUsed, rep.MemoryTotal)
	}
	s := newContainerSample(loadStats(t, "docker_stats_v1_precpu.json"), time.Now())
	if s.blk.a != 4096 || s.blk.b != 8192 {
		t.Errorf("blkio = %+v (\"Total\" must be ignored)", s.blk)
	}
}

func TestDockerCPUPercentClamp(t *testing.T) {
	var cur dockerCPUStats
	cur.CPUUsage.TotalUsage, cur.SystemUsage, cur.OnlineCPUs = 1000, 1100, 2
	if got := dockerCPUPercent(0, 1000, cur); got != 200 {
		t.Fatalf("clamp = %v", got)
	}
	if got := dockerCPUPercent(0, 0, cur); got != 0 {
		t.Fatalf("no baseline = %v", got)
	}
}

func TestFormatPorts(t *testing.T) {
	got := formatPorts([]dockerPort{
		{IP: "0.0.0.0", PrivatePort: 443, PublicPort: 8443, Type: "tcp"},
		{IP: "::", PrivatePort: 443, PublicPort: 8443, Type: "tcp"},
		{PrivatePort: 53, Type: "udp"},
		{PrivatePort: 53, Type: "udp"},
		{IP: "bogus\nheader", PrivatePort: 1, PublicPort: 1},
		{PrivatePort: 0},
	})
	want := []string{"0.0.0.0:8443->443/tcp", "53/udp", "[::]:8443->443/tcp"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// fakeDocker serves the Docker API on a unix socket.
func fakeDocker(t *testing.T, statsDelay time.Duration) (socket string, statsCalls *atomic.Int32) {
	t.Helper()
	dir, err := os.MkdirTemp("", "dkr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket = filepath.Join(dir, "docker.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := os.ReadFile(filepath.Join("testdata", "docker_containers.json"))
	stats, _ := os.ReadFile(filepath.Join("testdata", "docker_stats_v2_t1.json"))
	calls := &atomic.Int32{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /containers/json", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("all") != "1" {
			t.Error("list without all=1")
		}
		_, _ = w.Write(list)
	})
	mux.HandleFunc("GET /containers/{id}/stats", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("one-shot") != "true" || r.URL.Query().Get("stream") != "false" {
			t.Error("stats must be one-shot, non-streaming")
		}
		calls.Add(1)
		select {
		case <-time.After(statsDelay):
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(stats)
	})
	mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Platform":{"Name":"Podman Engine"},"Components":[{"Name":"Podman Engine"}]}`))
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return socket, calls
}

func TestDockerCollectorAgainstFakeDaemon(t *testing.T) {
	socket, calls := fakeDocker(t, 0)
	d := newDockerCollector(socket, time.Now)
	defer d.close()
	if !d.available() {
		t.Fatal("socket not detected")
	}

	reports, err := d.live(context.Background())
	if err != nil {
		t.Fatalf("live: %v", err)
	}
	// The invalid id is dropped; exited → state only; running → stats.
	if len(reports) != 2 || calls.Load() != 1 {
		t.Fatalf("reports = %+v, stats calls = %d", reports, calls.Load())
	}
	byRef := map[string]protocol.GuestReport{}
	for _, r := range reports {
		byRef[r.ExternalRef] = r
	}
	if r := byRef[protocol.DockerContainerRef(webID)]; r.State != "running" || r.MemoryUsed == 0 {
		t.Errorf("running container = %+v", r)
	}
	if r := byRef["docker:"+strings.Repeat("1", 64)]; r.State != "exited" || r.MemoryUsed != 0 {
		t.Errorf("exited container = %+v", r)
	}

	containers, truncated, err := d.containers(context.Background())
	if err != nil || truncated || len(containers) != 2 {
		t.Fatalf("containers = %+v, %v, %v", containers, truncated, err)
	}
	web := containers[1]
	if containers[0].ID == webID {
		web = containers[0]
	}
	if web.Name != "web" || web.Runtime != "podman" || web.Status != "Up 3 hours" ||
		!reflect.DeepEqual(web.Ports, []string{"0.0.0.0:8443->443/tcp", "80/tcp", "[::]:8443->443/tcp"}) ||
		!web.CreatedAt.Equal(time.Unix(1733900000, 0)) {
		t.Errorf("web container = %+v", web)
	}
	data, _ := json.Marshal(containers)
	if strings.Contains(string(data), "Secret") || strings.Contains(string(data), "label") {
		t.Fatalf("labels leaked into the inventory: %s", data)
	}
}

func TestDockerStatsBudget(t *testing.T) {
	socket, _ := fakeDocker(t, 10*time.Second)
	d := newDockerCollector(socket, time.Now)
	defer d.close()
	start := time.Now()
	reports, err := d.live(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > dockerStatsBudget+2*time.Second {
		t.Fatalf("budget not enforced: %v", elapsed)
	}
	// The running container's stats did not fit: only the exited one is reported.
	if len(reports) != 1 || reports[0].State != "exited" {
		t.Fatalf("reports = %+v", reports)
	}
}

func TestDockerUnavailable(t *testing.T) {
	d := newDockerCollector(filepath.Join(t.TempDir(), "none.sock"), time.Now)
	if d.available() {
		t.Fatal("missing socket reported available")
	}
	if _, err := d.live(context.Background()); err != errDockerUnavailable {
		t.Fatalf("err = %v", err)
	}
}
