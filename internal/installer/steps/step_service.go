package steps

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
)

func serviceStep() Step {
	return Step{
		ID:     StepService,
		Title:  "Start service",
		Weight: 1,
		Describe: func(*Context) string {
			return "Install the hardened systemd unit " + UnitName + ", enable it at boot and start it"
		},
		Run: runService,
	}
}

func runService(ctx context.Context, c *Context) error {
	group := ""
	if c.DockerGranted {
		group = c.DockerGroup()
	}
	unit := []byte(RenderUnit(group))
	current, _ := c.Sys.FS.ReadFile(c.Paths.Unit)
	if !bytes.Equal(current, unit) {
		c.Progress(0.2, "Writing "+c.Paths.Unit)
		if err := c.Sys.FS.MkdirAll(filepath.Dir(c.Paths.Unit), 0o755); err != nil {
			return err
		}
		if err := c.Sys.FS.WriteFileAtomic(c.Paths.Unit, unit, 0o644); err != nil {
			return fmt.Errorf("write unit: %w", err)
		}
		if err := c.Sys.FS.Chown(c.Paths.Unit, 0, 0); err != nil {
			return err
		}
	}

	c.Progress(0.4, "systemctl daemon-reload")
	if _, err := c.Exec(ctx, Command{Path: "systemctl", Args: []string{"daemon-reload"}}); err != nil {
		return systemdError(err)
	}

	// Stop a running agent first so the binary/config/unit changes apply,
	// and drop its state file so verification only accepts reports from
	// the freshly started process.
	if c.Env.Existing.ServiceActive {
		c.Progress(0.6, "Stopping the running agent")
		if _, err := c.Exec(ctx, Command{Path: "systemctl", Args: []string{"stop", UnitName}}); err != nil {
			return systemdError(err)
		}
	}
	if err := c.Sys.FS.Remove(c.Paths.StateFile); err != nil {
		c.Logf("could not reset %s: %v", c.Paths.StateFile, err)
	}

	c.Progress(0.8, "systemctl enable --now "+UnitName)
	c.ServiceStart = c.Sys.Clock.Now()
	if _, err := c.Exec(ctx, Command{Path: "systemctl", Args: []string{"enable", "--now", UnitName}}); err != nil {
		return systemdError(err)
	}
	if c.Env.Existing.ServiceActive {
		c.Note("restarted")
	} else {
		c.Note("enabled & started")
	}
	return nil
}

func systemdError(err error) error {
	return WithHint(err, "Inspect the service with: systemctl status "+UnitName+" && journalctl -u "+UnitName+" -n 50 --no-pager")
}
