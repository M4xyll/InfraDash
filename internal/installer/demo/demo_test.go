package demo

import (
	"context"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/installer/steps"
)

func runDemo(t *testing.T, d *Demo, opts steps.Options) (*steps.Result, error) {
	t.Helper()
	eng, err := steps.NewEngine(context.Background(), steps.Config{Options: opts, System: d.System})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	return eng.Run(context.Background())
}

func TestDemoFullFlow(t *testing.T) {
	d, err := New(Config{Speed: 200})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	env := steps.Detect(context.Background(), d.System, d.Paths)
	if !env.IsRoot || !env.Systemd || !env.Proxmox.Detected || env.Proxmox.Version != "8.3.2" {
		t.Fatalf("unexpected demo environment: %+v", env)
	}
	if !env.Docker.Socket {
		t.Log("docker socket unavailable in this temp dir (path too long?)")
	}

	opts := Options(steps.Options{Docker: steps.ChoiceYes})
	res, err := runDemo(t, d, opts)
	if err != nil {
		t.Fatalf("demo install failed: %v (hint: %s)", err, steps.HintOf(err))
	}
	if res.AssetID != AssetID || res.AgentVersion != AgentVersion || !res.Proxmox || !strings.HasSuffix(res.DashboardURL, AssetID) {
		t.Errorf("unexpected result: %+v", res)
	}

	// Re-run keeps the enrollment.
	opts.Token = ""
	res, err = runDemo(t, d, opts)
	if err != nil {
		t.Fatalf("demo re-run failed: %v", err)
	}
	if !res.KeptEnroll {
		t.Errorf("re-run did not keep the enrollment: %+v", res)
	}

	// Uninstall.
	if _, err := runDemo(t, d, steps.Options{Uninstall: true, PurgeProxmoxToken: true}); err != nil {
		t.Fatalf("demo uninstall failed: %v", err)
	}
}

func TestDemoFailOnce(t *testing.T) {
	for _, what := range []string{"checksum", "enroll", "verify"} {
		t.Run(what, func(t *testing.T) {
			d, err := New(Config{Speed: 200, FailOnce: what})
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			opts := Options(steps.Options{Docker: steps.ChoiceNo})
			if _, err := runDemo(t, d, opts); err == nil || steps.HintOf(err) == "" {
				t.Fatalf("first attempt should fail with a hint, got %v", err)
			}
			if _, err := runDemo(t, d, opts); err != nil {
				t.Fatalf("retry should succeed: %v", err)
			}
		})
	}
}
